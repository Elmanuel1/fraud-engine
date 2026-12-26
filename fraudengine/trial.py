"""Does a decision model find mules among the watched accounts sooner than waiting for a second sign?

Works only on simulated data: it needs the answers folder, and it sends facts about accounts to a service abroad.
"""
import argparse
import json
from concurrent.futures import ThreadPoolExecutor
from statistics import median

from .facts import WatchingEngine, customer_types
from .environment import opinion_service, settings_file
from .opinion import KINDS, answers_in, ask, decide
from .replay import replay
from .score import mule_accounts
from .settings import load_settings


def watch(folder, settings):
    engine = WatchingEngine(customer_types(folder), settings=settings)
    for _ in replay(folder, engine):
        pass
    return engine


def line(name, chosen, engine, mules):
    found = [s for s in chosen if s.account in mules]
    waits = [(case.review_at - s.at).total_seconds() / 3600
             for s in found if (case := engine.cases.by_account[s.account]).review_at]
    sooner = f"{median(waits):.0f} hours sooner than the second sign (middle case)" if waits else ""
    return f"{name:34}{len(found):>6}{len(chosen) - len(found):>8}   {sooner}"


def same_choice(answers):
    both = [answers.get(name, {}) for name in ("kind", "kind_reversed")]
    return (all(answer.get("type") == "choice" and answer.get("choice") in list(KINDS) for answer in both)
            and both[0]["choice"] == both[1]["choice"])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--data", default="data")
    parser.add_argument("--out", default="jev_answers.jsonl", help="where the facts and answers are written")
    parser.add_argument("--settings", default=settings_file(), help="your settings file")
    parser.add_argument("--at-once", type=int, default=4, help="how many questions to ask at the same time")
    options = parser.parse_args()
    settings, service = load_settings(options.settings), opinion_service()
    mules, engine = mule_accounts(options.data), watch(options.data, settings)
    snapshots = engine.snapshots
    print(f"{'Sent to a person':34}{'mules':>6}{'honest':>8}")
    print(line("Everyone still watched after a day", snapshots, engine, mules))
    print(line("Plain rule: passed money on", [s for s in snapshots if s.passed_on], engine, mules))
    if not service.key:
        print("\nJev was not asked: set OPENROUTER_API_KEY to include it.")
        return
    with ThreadPoolExecutor(options.at_once) as pool:
        replies = list(pool.map(lambda s: ask(s.facts, service), snapshots))
    chosen, same = [], 0
    with open(options.out, "w") as handle:
        for snapshot, reply in zip(snapshots, replies):
            answers = answers_in(reply)
            send, reasons = decide(answers, settings.second_opinion.yes_percent)
            same += same_choice(answers)
            if send:
                chosen.append(snapshot)
            handle.write(json.dumps({"account": snapshot.account, "facts": snapshot.facts, "answers": answers,
                                     "send": send, "reasons": reasons}) + "\n")
    print(line(service.model, chosen, engine, mules))
    print(line("Plain rule and Jev agree", [s for s in chosen if s.passed_on], engine, mules))
    print(f"\nSame description when the choices are reversed: {same} of {len(snapshots)}")
    print(f"Cost: ${sum(r['usage'].get('cost') or 0 for r in replies):.4f}. Answers are in {options.out}")


if __name__ == "__main__":
    main()
