#!/usr/bin/env python3
"""Run every Go fuzz target for a fixed time each and write the result as JUnit XML.

Usage: fuzz.py FUZZTIME JUNIT_FILE
  FUZZTIME  a Go duration for each target, for example 60s or 30m
A failing input is written by Go to testdata/fuzz/<Target>/ in the package: keep it in the
repository as a regression test. Each test case's time is the time that really ran.
"""
import pathlib
import subprocess
import sys
import time
import xml.etree.ElementTree as ET

ROOT = pathlib.Path(__file__).resolve().parent.parent
TARGETS = [
    ("./internal/helmrel", "FuzzDecode"),
    ("./internal/helmrel", "FuzzShort"),
    ("./internal/fix", "FuzzManifestStatefulSet"),
]


def main() -> int:
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        return 2
    fuzztime, junit = sys.argv[1], pathlib.Path(sys.argv[2])
    suite = ET.Element("testsuite", name="fuzz")
    failed = 0
    for pkg, target in TARGETS:
        start = time.monotonic()
        r = subprocess.run(["go", "test", "-run=^$", f"-fuzz=^{target}$", f"-fuzztime={fuzztime}", pkg],
                           cwd=ROOT, capture_output=True, text=True)
        took = time.monotonic() - start
        case = ET.SubElement(suite, "testcase", classname=pkg, name=target, time=f"{took:.1f}")
        print(f"{'ok  ' if r.returncode == 0 else 'FAIL'} {pkg} {target} ({took:.0f}s)")
        if r.returncode != 0:
            failed += 1
            f = ET.SubElement(case, "failure", message="fuzzing found a failing input")
            f.text = (r.stdout + r.stderr)[-4000:]
            print(r.stdout + r.stderr, file=sys.stderr)
    suite.set("tests", str(len(TARGETS)))
    suite.set("failures", str(failed))
    junit.parent.mkdir(parents=True, exist_ok=True)
    root = ET.Element("testsuites")
    root.append(suite)
    ET.ElementTree(root).write(junit, xml_declaration=True, encoding="utf-8")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
