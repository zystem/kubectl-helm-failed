#!/usr/bin/env python3
"""Fail when gofmt would change any Go file in the repository."""
import pathlib
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent


def main() -> int:
    out = subprocess.run(["gofmt", "-l", "."], cwd=ROOT, capture_output=True, text=True, check=True).stdout
    if out.strip():
        print("not formatted with gofmt:\n" + out, file=sys.stderr)
        return 1
    print("gofmt: all files are formatted")
    return 0


if __name__ == "__main__":
    sys.exit(main())
