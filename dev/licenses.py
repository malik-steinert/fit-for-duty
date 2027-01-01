#!/usr/bin/env python3
"""Collect the licences of everything that ends up in the binary and the image.

    dev/licenses.py            write THIRD_PARTY_LICENSES.md
    dev/licenses.py --check    fail if that file is not what would be written now

Covers the Go modules the binary links, Go itself, and the packages the interface is built from (everything in
ui/package-lock.json that is not only needed to build). Run after `npm ci` in ui/, the texts are read from node_modules.
"""
import hashlib, json, pathlib, re, subprocess, sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
OUT = ROOT / "THIRD_PARTY_LICENSES.md"
NAMES = re.compile(r"^(licen[sc]e|copying|notice)([.-].*)?$", re.I)
FENCE = "`" * 3


def texts(folder):
    found = sorted(p for p in pathlib.Path(folder).iterdir() if p.is_file() and NAMES.match(p.name))
    if not found:
        sys.exit(f"no licence text in {folder}")
    return "\n\n".join(p.read_text(errors="replace").replace("\r\n", "\n").strip() for p in found)


def go(*args):
    return subprocess.run(["go", *args], cwd=ROOT, check=True, capture_output=True, text=True).stdout


def parts():
    yield "Go " + go("env", "GOVERSION").strip().removeprefix("go"), texts(go("env", "GOROOT").strip())
    listed = go("list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", ".")
    for line in sorted(set(listed.splitlines())):
        path, version, folder = line.split("\t")
        yield f"{path} {version}", texts(folder)
    lock = json.loads((ROOT / "ui/package-lock.json").read_text())["packages"]
    for place, package in sorted(lock.items()):
        if place and not package.get("dev") and not package.get("devOptional"):
            yield f"{place.removeprefix('node_modules/')} {package['version']}", texts(ROOT / "ui" / place)


def document():
    groups = {}  # the same text is printed once, for everything it covers
    for name, text in parts():
        groups.setdefault(text, []).append(name)
    out = ["# Licences of third parties", "",
           "Fit for Duty itself is under the GNU Affero General Public License, version 3, see LICENSE. The binary and the",
           "image also hold the work of others, under the terms below. The image further carries the certificate bundle of",
           "the system it was built on (Mozilla's list as packaged by Debian, MPL-2.0).", ""]
    for text, names in sorted(groups.items(), key=lambda group: group[1][0].lower()):
        out += ["## " + names[0], *[f"Also: {name}  " for name in names[1:]], "", FENCE, text.replace(FENCE, "'" * 3), FENCE, ""]
    return "\n".join(out)


if __name__ == "__main__":
    wanted = document()
    if sys.argv[1:] == ["--check"]:
        if not OUT.exists() or OUT.read_text() != wanted:
            sys.exit("THIRD_PARTY_LICENSES.md is out of date: run dev/licenses.py")
    else:
        OUT.write_text(wanted)
        print(f"{OUT.name}: {wanted.count(chr(10) + '## ')} texts, sha256 {hashlib.sha256(wanted.encode()).hexdigest()[:12]}")
