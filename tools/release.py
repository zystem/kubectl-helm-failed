#!/usr/bin/env python3
"""Build the release files of kubectl-helm_failed from a clean tree.

Writes, into --out (a folder outside the repository):
  kubectl-helm_failed_<version>_<os>_<arch>.tar.gz   (binary + LICENSE)
  sha256sums.txt
  helm-failed.yaml                                   (krew manifest rendered from .krew.yaml)

The build is the same on every machine: one go command line (see build()), fixed file
times (the date of the commit), fixed owner. --check-reproducible builds twice and compares.
"""
import argparse
import gzip
import hashlib
import io
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
BINARY = "kubectl-helm_failed"
TARGETS = [("linux", "amd64"), ("linux", "arm64"), ("darwin", "amd64"), ("darwin", "arm64")]
VERSION_RE = re.compile(r"^v\d+\.\d+\.\d+$")


def run(args: list[str], env: dict | None = None) -> str:
    return subprocess.run(args, cwd=ROOT, env=env, check=True, capture_output=True, text=True).stdout


def sha256(path: pathlib.Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def build(version: str, commit: str, goos: str, goarch: str, dest: pathlib.Path) -> None:
    env = dict(os.environ, CGO_ENABLED="0", GOOS=goos, GOARCH=goarch)
    run(["go", "build", "-trimpath", "-buildvcs=false",
         f"-ldflags=-s -w -X main.version={version} -X main.commit={commit}",
         "-o", str(dest), "./cmd/" + BINARY], env=env)


def make_archive(binary: pathlib.Path, out: pathlib.Path, mtime: int) -> None:
    buf = io.BytesIO()
    with gzip.GzipFile(fileobj=buf, mode="wb", mtime=mtime, compresslevel=9) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.PAX_FORMAT) as tar:
            for name, path, mode in ((BINARY, binary, 0o755), ("LICENSE", ROOT / "LICENSE", 0o644)):
                data = path.read_bytes()
                ti = tarfile.TarInfo(name)
                ti.size, ti.mode, ti.mtime = len(data), mode, mtime
                ti.uid = ti.gid = 0
                ti.uname = ti.gname = ""
                tar.addfile(ti, io.BytesIO(data))
    out.write_bytes(buf.getvalue())


def render_manifest(version: str, sums: dict[str, str]) -> str:
    text = (ROOT / ".krew.yaml").read_text()
    text = text.replace("{{ .TagName }}", version)

    def uri_sha(m: re.Match) -> str:
        url = m.group(1)
        name = url.rsplit("/", 1)[1]
        return f"uri: {url}\n      sha256: {sums[name]}"

    text, n = re.subn(r'\{\{addURIAndSha "([^"]+)" [^}]*\}\}', uri_sha, text)
    if n != len(TARGETS):
        raise SystemExit(f".krew.yaml has {n} addURIAndSha entries, expected {len(TARGETS)}")
    return text


def make_release(version: str, out: pathlib.Path) -> dict[str, str]:
    commit = run(["git", "rev-parse", "HEAD"]).strip()
    mtime = int(run(["git", "show", "-s", "--format=%ct", "HEAD"]).strip())
    out.mkdir(parents=True, exist_ok=True)
    sums: dict[str, str] = {}
    with tempfile.TemporaryDirectory() as tmp:
        for goos, goarch in TARGETS:
            binary = pathlib.Path(tmp) / f"{goos}_{goarch}" / BINARY
            binary.parent.mkdir()
            build(version, commit, goos, goarch, binary)
            name = f"{BINARY}_{version}_{goos}_{goarch}.tar.gz"
            make_archive(binary, out / name, mtime)
            sums[name] = sha256(out / name)
    (out / "sha256sums.txt").write_text("".join(f"{h}  {n}\n" for n, h in sorted(sums.items())))
    (out / "helm-failed.yaml").write_text(render_manifest(version, sums))
    return sums


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--version", required=True, help="tag, for example v0.1.0")
    ap.add_argument("--out", required=True, type=pathlib.Path, help="output folder, outside the repository")
    ap.add_argument("--check-reproducible", action="store_true", help="build twice and compare")
    a = ap.parse_args()
    if not VERSION_RE.match(a.version):
        print(f"version {a.version!r} is not vMAJOR.MINOR.PATCH", file=sys.stderr)
        return 2
    out = a.out.resolve()
    if ROOT in (out, *out.parents):
        print("--out must be outside the repository", file=sys.stderr)
        return 2
    dirty = run(["git", "status", "--porcelain", "--untracked-files=all"])
    if dirty:
        print("the tree is not clean:\n" + dirty, file=sys.stderr)
        return 1
    sums = make_release(a.version, out)
    if a.check_reproducible:
        second = out.parent / (out.name + ".again")
        try:
            again = make_release(a.version, second)
        finally:
            shutil.rmtree(second, ignore_errors=True)
        if again != sums:
            print("two builds of the same commit differ:", file=sys.stderr)
            for n in sums:
                if sums[n] != again.get(n):
                    print(f"  {n}: {sums[n]} != {again.get(n)}", file=sys.stderr)
            return 1
        print("reproducible: two builds give the same SHA-256 for every archive")
    for n, h in sorted(sums.items()):
        print(f"{h}  {n}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
