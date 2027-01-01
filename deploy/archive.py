#!/usr/bin/env python3
"""Pack the binaries from check.sh for an installation without Docker: deploy/archive.py OUT_DIR

Writes fit-for-duty-linux-amd64.tar.gz, fit-for-duty-linux-arm64.tar.gz and SHA256SUMS. Each archive holds one folder with
the program, its licences, a service for systemd and the settings to fill in; docs/install.md says what to do with them.
The same input always gives the same bytes: fixed order, owner and time.
"""
import gzip, hashlib, io, pathlib, sys, tarfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
ARCHITECTURES = ("amd64", "arm64")
# What an archive holds: the name in it, where that comes from, and its mode.
FILES = {
    "fit-for-duty": ("fit-for-duty-{arch}", 0o755),
    "fit-for-duty.service": ("deploy/fit-for-duty.service", 0o644),
    "fit-for-duty.env": (".env.example", 0o600),
    "LICENSE": ("LICENSE", 0o644),
    "THIRD_PARTY_LICENSES.md": ("THIRD_PARTY_LICENSES.md", 0o644),
}


def archive(arch):
    folder = f"fit-for-duty-linux-{arch}"
    raw = io.BytesIO()
    with gzip.GzipFile(fileobj=raw, mode="wb", mtime=0) as packed, tarfile.open(fileobj=packed, mode="w", format=tarfile.PAX_FORMAT) as tar:
        top = tarfile.TarInfo(folder)
        top.type, top.mode = tarfile.DIRTYPE, 0o755
        tar.addfile(top)
        for name, (source, mode) in FILES.items():
            data = (ROOT / source.format(arch=arch)).read_bytes()
            info = tarfile.TarInfo(f"{folder}/{name}")
            info.size, info.mode = len(data), mode
            tar.addfile(info, io.BytesIO(data))
    return folder + ".tar.gz", raw.getvalue()


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    out = pathlib.Path(sys.argv[1])
    out.mkdir(parents=True)
    sums = ""
    for arch in ARCHITECTURES:
        name, data = archive(arch)
        (out / name).write_bytes(data)
        sums += f"{hashlib.sha256(data).hexdigest()}  {name}\n"
    (out / "SHA256SUMS").write_text(sums)
    print(sums, end="")
