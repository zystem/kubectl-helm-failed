#!/usr/bin/env python3
"""Fail when the statement coverage in a Go cover profile is below a minimum.

Usage: check_coverage.py COVER_PROFILE MIN_PERCENT
"""
import sys


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    total = covered = 0
    with open(sys.argv[1], encoding="utf-8") as f:
        next(f)  # "mode: set"
        for line in f:
            _, rest = line.rsplit(":", 1)
            _, stmts, count = rest.split()
            total += int(stmts)
            if int(count) > 0:
                covered += int(stmts)
    if total == 0:
        print("no statements in the profile", file=sys.stderr)
        return 1
    pct = 100.0 * covered / total
    print(f"statement coverage {pct:.1f}% ({covered}/{total}), minimum {float(sys.argv[2]):.1f}%")
    return 0 if pct >= float(sys.argv[2]) else 1


if __name__ == "__main__":
    sys.exit(main())
