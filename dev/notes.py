#!/usr/bin/env python3
"""What CHANGELOG.md says about one release: dev/notes.py VERSION prints its section, dev/notes.py --check reads all.

A release on GitHub takes its text from here, so a version without a section, or with an empty one, is an error.
"""
import datetime, pathlib, re, sys

CHANGELOG = pathlib.Path(__file__).resolve().parent.parent / "CHANGELOG.md"
HEADING = re.compile(r"^## (\d+)\.(\d+)\.(\d+) \((\d{4}-\d\d-\d\d)\)$")


def sections():
    """Version, day and text of every release, in the order of the file."""
    found, current = [], None
    for number, line in enumerate(CHANGELOG.read_text().splitlines(), 1):
        if line.startswith("## "):
            heading = HEADING.match(line)
            if line == "## Unreleased":  # what the next release will say; no release carries it
                current = None
                continue
            if not heading:
                sys.exit(f"CHANGELOG.md:{number}: a release is headed like \"## 1.2.3 (2027-01-31)\", not \"{line}\"")
            try:
                day = datetime.date.fromisoformat(heading[4])
            except ValueError:
                sys.exit(f"CHANGELOG.md:{number}: {heading[4]} is not a day")
            current = [tuple(map(int, heading.groups()[:3])), day, []]
            found.append(current)
        elif current:
            current[2].append(line)
    return [(version, day, "\n".join(lines).strip()) for version, day, lines in found]


def check():
    releases = sections()
    if not releases:
        sys.exit("CHANGELOG.md names no release")
    for (version, day, text), later in zip(releases, [None] + releases[:-1]):
        name = ".".join(map(str, version))
        if not text:
            sys.exit(f"CHANGELOG.md: {name} says nothing")
        if later and (version >= later[0] or day > later[1]):
            sys.exit(f"CHANGELOG.md: {name} stands below {'.'.join(map(str, later[0]))} but is not older: newest first")
    return releases


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["--check"]:
            print("changelog: %d releases, newest %s" % (len(check()), ".".join(map(str, check()[0][0]))))
        case [wanted] if re.fullmatch(r"\d+\.\d+\.\d+", wanted):
            text = next((text for version, _, text in check() if ".".join(map(str, version)) == wanted), None)
            if text is None:
                sys.exit(f"CHANGELOG.md has no section for {wanted}: write it before the tag")
            print(text)
        case _:
            sys.exit(__doc__)
