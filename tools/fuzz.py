#!/usr/bin/env python3
"""Run every Go fuzz target and write the result as JUnit XML. The one entry point of fuzzing.

Usage: fuzz.py --seconds N --corpus DIR --crashes DIR --junit FILE

  --seconds N   the time for all targets together; each target gets N divided by the number of targets
  --corpus DIR  a folder that outlives the run: DIR/<target>/ holds the corpus of each target. An empty
                folder is seeded from testdata/fuzz/<target>/ of the package. Go keeps the corpus small
                by itself (there is no merge step); the fuzz cache of Go is pointed at DIR.
  --crashes DIR each failing input goes to DIR/<target>/ and is taken out of the source tree. Inputs that
                are already there are replayed first (they are copied into the corpus, which Go runs as
                seeds at the start).
  --junit FILE  one test case per target with the properties seconds_requested, seconds_measured,
                execs, corpus_files. A crash is a failure; a target that did not run is an error.

Exit 0 only when no target failed and each one measured at least 90 % of its seconds. No network is
used by the script and no secret is read; nothing is written outside the three given places and the
Go build cache. The Go version is the one in go.mod (the toolchain does the choosing).
"""
import argparse
import pathlib
import re
import shutil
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
ELAPSED = re.compile(r"elapsed: (?:(\d+)h)?(?:(\d+)m)?(\d+)s")
EXECS = re.compile(r"execs: (\d+)")
MIN_SHARE = 0.9


def files(d: pathlib.Path) -> set[str]:
    return {p.name for p in d.iterdir() if p.is_file()} if d.is_dir() else set()


def parse_output(text: str) -> tuple[int, int]:
    """Return (seconds, execs) from the last progress lines of the Go fuzzer."""
    seconds = 0
    for m in ELAPSED.finditer(text):
        h, mi, s = (int(x or 0) for x in m.groups())
        seconds = h * 3600 + mi * 60 + s
    execs = [int(x) for x in EXECS.findall(text)]
    return seconds, (execs[-1] if execs else 0)


def prepare(pkg: str, target: str, corpus: pathlib.Path, crashes: pathlib.Path) -> None:
    tdir = corpus / target
    tdir.mkdir(parents=True, exist_ok=True)
    if not files(tdir):
        for name in files(ROOT / pkg / "testdata" / "fuzz" / target):
            shutil.copyfile(ROOT / pkg / "testdata" / "fuzz" / target / name, tdir / name)
    for name in files(crashes / target):
        shutil.copyfile(crashes / target / name, tdir / ("crash-" + name))


def run_target(pkg: str, target: str, secs: int, corpus: pathlib.Path, crashes: pathlib.Path):
    prepare(pkg, target, corpus, crashes)
    tree = ROOT / pkg / "testdata" / "fuzz" / target
    before = files(tree)
    # The package goes first: `go test` reads flags it does not know (like -test.fuzzcachedir) after it.
    r = subprocess.run(["go", "test", pkg, "-run=^$", f"-fuzz=^{target}$", f"-fuzztime={secs}s",
                        f"-test.fuzzcachedir={corpus}"],
                       cwd=ROOT, capture_output=True, text=True)
    out = r.stdout + r.stderr
    new = files(tree) - before
    for name in new:
        (crashes / target).mkdir(parents=True, exist_ok=True)
        shutil.move(str(tree / name), str(crashes / target / name))
    return r.returncode, out, parse_output(out), sorted(new)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--seconds", type=int, required=True)
    ap.add_argument("--corpus", type=pathlib.Path, required=True)
    ap.add_argument("--crashes", type=pathlib.Path, required=True)
    ap.add_argument("--junit", type=pathlib.Path, required=True)
    a = ap.parse_args()
    if a.seconds < len(TARGETS):
        print(f"--seconds must be at least {len(TARGETS)}", file=sys.stderr)
        return 2
    per = a.seconds // len(TARGETS)
    a.corpus.mkdir(parents=True, exist_ok=True)
    a.crashes.mkdir(parents=True, exist_ok=True)
    suite = ET.Element("testsuite", name="fuzz")
    bad = 0
    for pkg, target in TARGETS:
        start = time.monotonic()
        rc, out, (measured, execs), new = run_target(pkg, target, per, a.corpus.resolve(), a.crashes.resolve())
        case = ET.SubElement(suite, "testcase", classname=pkg, name=target,
                             time=f"{time.monotonic() - start:.1f}")
        props = ET.SubElement(case, "properties")
        corpus_files = len(files(a.corpus / target))
        for k, v in [("seconds_requested", per), ("seconds_measured", measured), ("execs", execs),
                     ("corpus_files", corpus_files)]:
            ET.SubElement(props, "property", name=k, value=str(v))
        if rc != 0:
            bad += 1
            f = ET.SubElement(case, "failure", message="fuzzing failed" + (f", new crash input(s): {new}" if new else ""))
            f.text = out[-4000:]
            verdict = "FAIL"
        elif measured < MIN_SHARE * per:
            bad += 1
            e = ET.SubElement(case, "error", message=f"measured {measured} s of {per} s requested (below 90 %)")
            e.text = out[-4000:]
            verdict = "ERR "
        else:
            verdict = "ok  "
        print(f"{verdict} {pkg} {target}: {measured}/{per} s, {execs} execs, {corpus_files} corpus files")
        if rc != 0:
            print(out[-4000:], file=sys.stderr)
    suite.set("tests", str(len(TARGETS)))
    suite.set("failures", str(bad))
    a.junit.parent.mkdir(parents=True, exist_ok=True)
    root = ET.Element("testsuites")
    root.append(suite)
    ET.ElementTree(root).write(a.junit, xml_declaration=True, encoding="utf-8")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
