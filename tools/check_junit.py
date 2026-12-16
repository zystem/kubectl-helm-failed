#!/usr/bin/env python3
"""Fail unless a JUnit XML file is complete, has tests, and has no failures or errors."""
import sys
import xml.etree.ElementTree as ET


def main() -> int:
    if len(sys.argv) != 2:
        print("usage: check_junit.py FILE", file=sys.stderr)
        return 2
    try:
        root = ET.parse(sys.argv[1]).getroot()
    except (OSError, ET.ParseError) as e:
        print(f"junit file unusable: {e}", file=sys.stderr)
        return 1
    suites = [root] if root.tag == "testsuite" else list(root.iter("testsuite"))
    tests = sum(int(s.get("tests", 0)) for s in suites)
    bad = sum(int(s.get("failures", 0)) + int(s.get("errors", 0)) for s in suites)
    print(f"tests={tests} failed={bad}")
    return 0 if tests > 0 and bad == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
