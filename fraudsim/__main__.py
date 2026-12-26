import argparse
from collections import Counter

from .simulate import simulate, write


def count(minimum):
    def parse(text):
        value = int(text)
        if value < minimum:
            raise argparse.ArgumentTypeError(f"must be at least {minimum}")
        return value
    return parse


def share(text):
    value = float(text)
    if not 0 <= value <= 1:
        raise argparse.ArgumentTypeError("must be between 0 and 1")
    return value


def main():
    parser = argparse.ArgumentParser(prog="fraudsim", description="Generate synthetic bank data with known fraud.")
    parser.add_argument("--customers", type=count(200), default=2_000)
    parser.add_argument("--days", type=count(14), default=90)
    parser.add_argument("--seed", type=int, default=1, help="same seed, same data")
    parser.add_argument("--rings", type=count(1), default=6, help="mule rings")
    parser.add_argument("--takeovers", type=count(0), default=40)
    parser.add_argument("--scams", type=count(0), default=80)
    parser.add_argument("--inflows", type=count(0), default=40, help="frauds on other banks landing on mules here")
    parser.add_argument("--graduates", type=share, default=0.0,
                        help="share of older student accounts whose owner finished studying and never upgraded")
    parser.add_argument("--rules-2026", action="store_true",
                        help="the July 2026 cap on new phones and accounts, and the fraud that works around it")
    parser.add_argument("--watchlist", type=share, metavar="SHARE",
                        help="also write the national fraud watchlist, with this share of mules listed by other banks")
    parser.add_argument("--start", default="2026-01-01")
    parser.add_argument("--out", default="data")
    options = vars(parser.parse_args())
    out, listed_elsewhere = options.pop("out"), options.pop("watchlist")
    if options["rings"] * 40 > options["customers"]:
        parser.error("too many rings: allow at least 40 customers per ring")
    bank, fraud = simulate(**options)
    write(bank, fraud, out, listed_elsewhere, options["seed"])
    total, bad = len(bank.transactions), len(bank.labels)
    print(f"{len(bank.customers):,} customers, {total:,} transactions, {len(bank.events):,} events -> {out}/")
    print(f"{bad:,} fraudulent transactions ({bad / total:.2%})")
    for pattern, number in sorted(Counter(x.pattern for _, x in bank.labels).items()):
        print(f"  {pattern}: {number:,}")
    if fraud.missed:
        print(f"{fraud.missed} incidents skipped: no customer had enough money")


if __name__ == "__main__":
    main()
