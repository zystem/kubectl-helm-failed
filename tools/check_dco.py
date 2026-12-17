#!/usr/bin/env python3
"""Developer Certificate of Origin check: every commit in BASE..HEAD must carry a
"Signed-off-by: Name <email>" trailer whose email is the commit author's email.

Merge commits are skipped. Commits of bots (author name ends with "[bot]") are skipped: a bot is not a
person who can make the assertion; its pull requests are merged by the maintainer, whose web merge carries a sign-off.

Usage: check_dco.py BASE HEAD
"""
import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
TRAILER = re.compile(r"^.+ <([^<>]+)>$")


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    base, head = sys.argv[1], sys.argv[2]
    fmt = "%H%x1f%an%x1f%ae%x1f%(trailers:key=Signed-off-by,valueonly,separator=%x1d)%x1e"
    out = subprocess.run(["git", "log", "--no-merges", f"--format={fmt}", f"{base}..{head}"],
                         cwd=ROOT, capture_output=True, text=True, check=True).stdout
    bad, n = [], 0
    for rec in out.split("\x1e"):
        rec = rec.strip("\n")
        if not rec:
            continue
        sha, name, email, trailers = rec.split("\x1f")
        n += 1
        if name.endswith("[bot]"):
            continue
        emails = {m.group(1).lower() for t in trailers.split("\x1d") if (m := TRAILER.match(t.strip()))}
        if email.lower() not in emails:
            bad.append(f"{sha[:12]} by {name} <{email}>: no 'Signed-off-by: {name} <{email}>'")
    print(f"checked {n} commit(s) in {base[:12]}..{head[:12]}")
    if bad:
        print("commits without a matching Signed-off-by (use `git commit -s`):\n  " + "\n  ".join(bad), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
