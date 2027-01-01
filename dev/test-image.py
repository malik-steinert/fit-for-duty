#!/usr/bin/env python3
"""Boot the built image in a throwaway VM: dev/test-image.py OUT_DIR

OUT_DIR is what deploy/image.py wrote, or any other image in the OCI layout, such as one built from the Dockerfile.

Being root, changing owners and giving up root can only be tested for real where root exists, and this test is meant to
run without Docker and without root. So the amd64 image becomes the file system of a tiny VM (kernel of the host, busybox,
no network, no disk). Needs qemu-system-x86_64 and a static busybox: the installed ones (Debian and Ubuntu: qemu-system-x86,
busybox-static), or ones unpacked below FFD_VM_TOOLS.
"""
import gzip, io, json, os, pathlib, re, subprocess, sys, tarfile

TOOLS = pathlib.Path(os.environ.get("FFD_VM_TOOLS", "/"))
KERNEL = sorted(pathlib.Path("/boot").glob("vmlinuz-*"))[-1]

INIT = r"""#!/bin/busybox sh
/bin/busybox --install -s /bin
export PATH=/bin
mount -t proc proc /proc; mount -t devtmpfs dev /dev; ifconfig lo up
url=http://127.0.0.1:8080
echo old > /image/config/notes.txt
start() { env -i @ENV@ PUID=1234 PGID=2345 chroot /image /fit-for-duty 2>&1 & 
  for i in $(seq 60); do sleep 1; env -i @ENV@ chroot /image /fit-for-duty healthcheck 2>/dev/null && break; done; pid=$(pidof fit-for-duty); }
post() { wget -q -S -O - --header 'Content-Type: application/json' --header "Cookie: $cookie" --post-data "$2" $url$1 2>&1; }
echo "check before: $(env -i @ENV@ chroot /image /fit-for-duty healthcheck 2>&1 | grep -c refused)"
start
echo "check ids: $(grep -E '^(Uid|Gid|Groups)' /proc/$pid/status | tr -s '\t ' ' ' | tr '\n' ' ')"
echo "check nobody yet: $(post /api/login '{"user":"morgan","password":"a long password"}' | grep -o 'HTTP/1.1 [0-9]*')"
echo "check first account: $(post /api/setup '{"user":"morgan","password":"a long password"}' | grep -o 'HTTP/1.1 [0-9]*')"
echo "check wrong: $(post /api/login '{"user":"morgan","password":"nope"}' | grep -o 'HTTP/1.1 [0-9]*')"
cookie=$(post /api/login '{"user":"morgan","password":"a long password"}' | sed -n 's/.*Set-Cookie: \([^;]*\);.*/\1/p')
new=$(env -i @ENV@ chroot /image /fit-for-duty reset-password morgan | sed -n 's/^New password for morgan: //p')
echo "check reset: $(env -i @ENV@ chroot /image /fit-for-duty reset-password nobody 2>&1 | grep -c 'no account')"
echo "check old password after reset: $(post /api/login '{"user":"morgan","password":"a long password"}' | grep -o 'HTTP/1.1 [0-9]*')"
echo "check new password: $(post /api/login "{\"user\":\"morgan\",\"password\":\"$new\"}" | grep -o 'HTTP/1.1 [0-9]*')"
cookie=$(post /api/login "{\"user\":\"morgan\",\"password\":\"$new\"}" | sed -n 's/.*Set-Cookie: \([^;]*\);.*/\1/p')
echo "check save: $(post /api/entries '{"day":"2026-12-27","time":"12:00","name":"Tasse Kaffee","kcal":4}' | grep -o 'HTTP/1.1 [0-9]*')"
kill $pid; wait
start
echo "check no second first account: $(post /api/setup '{"user":"eve","password":"a long password"}' | grep -o 'HTTP/1.1 [0-9]*')"
echo "check after restart: $(wget -q -O - --header "Cookie: $cookie" $url/api/days/2026-12-27 | grep -o 'Tasse Kaffee')"
echo "check page: $(wget -q -O - $url/ | grep -o '<title>.*</title>')"
ls -ln /image/config | sed 's/^/check file: /'
ls -lnd /image/config | sed 's/^/check folder: /'
echo "check licences: $(ls /image/licenses | tr '\n' ' ')"
echo "check done"
poweroff -f
"""


def entry(name, mode, data=b"", *, number=[1]):
    """One file in the cpio format of an initramfs, owned by root."""
    number[0] += 1
    path = name.encode() + b"\0"
    fields = (number[0], mode, 0, 0, 1, 0, len(data), 0, 0, 0, 0, len(path), 0)
    head = b"070701" + b"".join(b"%08X" % f for f in fields) + path
    return head + b"\0" * (-len(head) % 4) + data + b"\0" * (-len(data) % 4)


def main(out):
    def blob(d):  # deploy/image.py keeps its blobs in one folder, the OCI layout in one per algorithm
        name = d["digest"].removeprefix("sha256:")
        return next(p for p in (out / "blobs" / name, out / "blobs" / "sha256" / name) if p.exists()).read_bytes()

    index = json.loads((out / "index.json").read_bytes())
    # An image built for one platform need not say which.
    listed = index["manifests"]
    manifest = json.loads(blob(next((m for m in listed if m.get("platform", {}).get("architecture") == "amd64"), listed[0])))
    config = json.loads(blob(manifest["config"]))["config"]
    archive = [entry(folder, 0o040755) for folder in ("bin", "proc", "dev", "image")]
    archive.append(entry("bin/busybox", 0o100755, (TOOLS / "usr/bin/busybox").read_bytes()))
    archive.append(entry("init", 0o100755, INIT.replace("@ENV@", " ".join(config["Env"])).encode()))
    for packed in manifest["layers"]:
        with tarfile.open(fileobj=io.BytesIO(gzip.decompress(blob(packed)))) as layer:
            for item in layer:
                if not (item.isdir() or item.isfile()) or item.name in (".", "./"):
                    continue
                kind = 0o040000 if item.isdir() else 0o100000
                archive.append(entry("image/" + item.name.removeprefix("./"), kind | item.mode, b"" if item.isdir() else layer.extractfile(item).read()))
    archive.append(entry("TRAILER!!!", 0))
    initramfs = out / "initramfs"
    initramfs.write_bytes(b"".join(archive))
    share = TOOLS / "usr/share"
    # edd=off: asking the BIOS for disks can hang forever in a VM without one
    run = subprocess.run([TOOLS / "usr/bin/qemu-system-x86_64", "-L", share / "qemu", "-L", share / "seabios", "-m", "768", "-nographic",
                          "-no-reboot", "-nic", "none", "-cpu", "max", "-kernel", KERNEL, "-initrd", initramfs, "-append", "console=ttyS0 quiet panic=-1 edd=off"],
                         stdin=subprocess.DEVNULL, capture_output=True, text=True, errors="replace", timeout=600,
                         env={**os.environ, "LD_LIBRARY_PATH": str(TOOLS / "usr/lib/x86_64-linux-gnu")})
    seen = "\n".join(re.findall(r"^.*?(check .*?)\r?$", run.stdout, re.M))
    print(seen or run.stdout[-3000:] + run.stderr[-1000:])
    wanted = [r"before: 1", r"ids: Uid: 1234 1234 1234 1234 Gid: 2345 2345 2345 2345 Groups: 2345", r"nobody yet: HTTP/1.1 401",
              r"first account: HTTP/1.1 204", r"wrong: HTTP/1.1 401", r"reset: 1", r"old password after reset: HTTP/1.1 401", r"new password: HTTP/1.1 204", r"save: HTTP/1.1 201", r"no second first account: HTTP/1.1 409", r"after restart: Tasse Kaffee", r"page: <title>", r"file: -rw------- +1 1234 +2345 .*fit-for-duty.db$", r"file: -rw-r--r-- +1 0 +0 .*notes.txt",
              r"folder: drwxr-xr-x +\d+ 1234 +2345", r"licences: LICENSE THIRD_PARTY_LICENSES.md", r"done"]
    missing = [w for w in wanted if not re.search("check " + w, seen, re.M)]
    sys.exit(f"FAILED: {missing}" if missing else print("ok: image") or 0)


if __name__ == "__main__":
    main(pathlib.Path(sys.argv[1]))
