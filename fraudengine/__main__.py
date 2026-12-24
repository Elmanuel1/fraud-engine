import argparse
import sys
from statistics import median

from .engine import Engine
from .environment import model_file, opinion_service, settings_file
from .facts import WatchingEngine, customer_types
from .learning import LearningEngine
from .model import load_model
from .opinion import second_opinion
from .replay import replay
from .score import mark, mark_cases, report
from .settings import load_settings, rules_that_stop_alone


def main():
    parser = argparse.ArgumentParser(prog="fraudengine", description="Replay bank data and score the decisions.")
    parser.add_argument("--data", default="data")
    parser.add_argument("--second-opinion", action="store_true",
                        help="ask a hosted model about watched accounts; simulated data only")
    parser.add_argument("--model", help="check decisions with a model made by fraudengine.train")
    parser.add_argument("--settings", default=settings_file(), help="your settings file; only the lines that differ from ours")
    options = parser.parse_args()
    try:
        settings = load_settings(options.settings)
        service = opinion_service() if options.second_opinion else None
        model = load_model(path) if (path := options.model or model_file()) and not options.second_opinion else None
    except ValueError as error:
        parser.error(str(error))
    for name in rules_that_stop_alone(settings):
        print(f"Warning: with these settings, {name} can stop a payment without any other sign", file=sys.stderr)
    if options.model and options.second_opinion:
        parser.error("--model cannot be combined with --second-opinion")
    if options.second_opinion:
        if not service.key:
            parser.error("--second-opinion needs OPENROUTER_API_KEY")
        engine = WatchingEngine(customer_types(options.data),
                                second_opinion(service, settings.second_opinion.yes_percent), settings)
    elif model:
        engine = LearningEngine(model, settings)
    else:
        engine = Engine(settings)
    print(f"Settings version {settings.version}")
    print(report(mark(options.data, replay(options.data, engine))))
    print("\nWarning signs")
    for name, value in mark_cases(options.data, engine.cases).items():
        print(f"  {name}: {f'median {median(value)}' if isinstance(value, list) and value else value}")
    print("\nFirst in the review queue")
    for case in engine.cases.review_queue()[:5]:
        print(f"  {case.account}  {settings.country.currency}{case.received // settings.country.small_units:,}  {'; '.join(case.reasons)}"
              + (f"; {len(case.to_check)} doubtful payments to check" if case.to_check else ""))


if __name__ == "__main__":
    main()
