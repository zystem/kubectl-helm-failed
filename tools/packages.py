#!/usr/bin/env python3
"""Make the deb, rpm and AppImage of the release from the binaries inside the release archives.

  python3 -I tools/packages.py --ci DIR --dist DIR --version vX.Y.Z --tools DIR

--ci is a checkout of zystem/ci (its tools/package.py makes the packages), --dist is the folder
that tools/release.py wrote (the archives are read, the packages are written there), --tools is
the folder of `package.py tools`. The binary of a package is the one in the linux archive of the
same architecture, so the packages carry the same bytes as the archives; nothing is built again.
Each package is made twice by package.py, which fails unless both runs are the same bytes.
"""
import argparse
import pathlib
import subprocess
import sys
import tarfile
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
BINARY = "kubectl-helm_failed"  # the file in the archive (the name kubectl finds)
NAME = "kubectl-helm-failed"  # the name of the packages (a deb or rpm name has no underscore)
ARCHES = ("amd64", "arm64")
KINDS = "deb rpm appimage"


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--ci", required=True, type=pathlib.Path)
    ap.add_argument("--dist", required=True, type=pathlib.Path)
    ap.add_argument("--version", required=True)
    ap.add_argument("--tools", required=True, type=pathlib.Path)
    a = ap.parse_args()
    package = a.ci / "tools" / "package.py"
    if not package.is_file():
        print(f"{package} does not exist", file=sys.stderr)
        return 2
    for arch in ARCHES:
        archive = a.dist / f"{BINARY}_{a.version}_linux_{arch}.tar.gz"
        if not archive.is_file():
            print(f"{archive} does not exist", file=sys.stderr)
            return 2
        with tempfile.TemporaryDirectory() as tmp:
            with tarfile.open(archive) as t:
                member = t.getmember(BINARY)
                if not member.isfile():
                    print(f"{BINARY} in {archive.name} is not a file", file=sys.stderr)
                    return 1
                data = t.extractfile(member).read()
            binary = pathlib.Path(tmp) / NAME
            binary.write_bytes(data)
            r = subprocess.run(
                [sys.executable, "-I", str(package), "build", "--name", NAME, "--binary", str(binary),
                 "--version", a.version, "--arch", arch, "--kinds", KINDS, "--src", str(ROOT),
                 "--tools", str(a.tools), "--out", str(a.dist)],
                check=False)
            if r.returncode != 0:
                print(f"package.py failed for {arch}", file=sys.stderr)
                return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
