#!/usr/bin/env python3
"""Every reference to zystem/ci in the workflows is the same commit.

The calls of the shared workflows (`uses: zystem/ci/.github/workflows/X.yml@HASH`) are moved by
Dependabot; the checkout of zystem/ci in release.yml (`repository: zystem/ci` and `ref: HASH`) is
not, so this check fails when the two differ.
"""
import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
USES = re.compile(r"uses:\s*zystem/ci/\.github/workflows/[\w.-]+@([0-9a-f]{40})\b")
CHECKOUT = re.compile(r"repository:\s*zystem/ci\s*\n\s*ref:\s*([0-9a-f]{40})\b")


def main() -> int:
    found: dict[str, list[str]] = {}
    for path in sorted((ROOT / ".github" / "workflows").glob("*.yml")):
        text = path.read_text(encoding="utf-8")
        for rx in (USES, CHECKOUT):
            for m in rx.finditer(text):
                found.setdefault(m.group(1), []).append(path.name)
    if not found:
        print("no reference to zystem/ci found", file=sys.stderr)
        return 1
    if len(found) != 1:
        print("zystem/ci is referenced at different commits:", file=sys.stderr)
        for h, files in sorted(found.items()):
            print(f"  {h}: {', '.join(sorted(set(files)))}", file=sys.stderr)
        return 1
    (h, files), = found.items()
    print(f"zystem/ci: one commit {h} in {len(files)} references")
    return 0


if __name__ == "__main__":
    sys.exit(main())
