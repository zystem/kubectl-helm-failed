#!/usr/bin/env python3
"""Verify the signed provenance (GitHub artifact attestation) of every archive and SBOM in a folder.

Each file must have its own bundle next to it, <file>.intoto.jsonl."""
import pathlib
import subprocess
import sys


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: verify_release.py DIST_DIR OWNER/REPO", file=sys.stderr)
        return 2
    dist, repo = pathlib.Path(sys.argv[1]), sys.argv[2]
    files = sorted([*dist.glob("*.tar.gz"), *dist.glob("*.sbom.cdx.json")])
    if not files:
        print("no archives to verify", file=sys.stderr)
        return 1
    bad = 0
    for f in files:
        bundle = f.with_name(f.name + ".intoto.jsonl")
        if not bundle.is_file():
            print(f"FAIL {f.name}: no {bundle.name} next to it", file=sys.stderr)
            bad += 1
            continue
        r = subprocess.run(["gh", "attestation", "verify", str(f), "--repo", repo],
                           capture_output=True, text=True)
        print(f"{'ok  ' if r.returncode == 0 else 'FAIL'} {f.name}")
        if r.returncode != 0:
            print(r.stdout + r.stderr, file=sys.stderr)
            bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
