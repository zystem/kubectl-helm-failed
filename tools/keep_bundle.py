#!/usr/bin/env python3
"""Copy the attestation bundle of one file next to it as <file>.intoto.jsonl."""
import pathlib
import shutil
import sys


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: keep_bundle.py BUNDLE FILE", file=sys.stderr)
        return 2
    bundle, target = pathlib.Path(sys.argv[1]), pathlib.Path(sys.argv[2])
    if not bundle.is_file() or not target.is_file():
        print(f"missing: {bundle} or {target}", file=sys.stderr)
        return 1
    shutil.copyfile(bundle, target.with_name(target.name + ".intoto.jsonl"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
