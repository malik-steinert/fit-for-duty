#!/usr/bin/env python3
"""Pack the binaries from check.sh into an OCI image for amd64 and arm64 and push it. No Docker needed.

    deploy/image.py build OUT_DIR          write layers, configs, manifests and the index, print its digest
    deploy/image.py push OUT_DIR TAG...    upload exactly these files; user and token come from REGISTRY_USER, REGISTRY_TOKEN

The image goes to REGISTRY_IMAGE, by default ghcr.io/malik-steinert/fit-for-duty. A fork names its own.
"""
import base64, gzip, hashlib, io, json, os, pathlib, sys, tarfile, urllib.error, urllib.parse, urllib.request

REGISTRY, REPOSITORY = os.environ.get("REGISTRY_IMAGE", "ghcr.io/malik-steinert/fit-for-duty").split("/", 1)
SOURCE = "https://github.com/malik-steinert/fit-for-duty"
ARCHITECTURES = ("amd64", "arm64")
CERTIFICATES = "/etc/ssl/certs/ca-certificates.crt"  # to reach an AI service or a database over TLS
ROOT = pathlib.Path(__file__).resolve().parent.parent
OCI = "application/vnd.oci.image."
INDEX, MANIFEST, CONFIG, LAYER = OCI + "index.v1+json", OCI + "manifest.v1+json", OCI + "config.v1+json", OCI + "layer.v1.tar+gzip"


def digest(data):
    return "sha256:" + hashlib.sha256(data).hexdigest()


def descriptor(kind, data, **more):
    return {"mediaType": kind, "digest": digest(data), "size": len(data), **more}


def layer(arch):
    """The same input always gives the same bytes: fixed order, owner and time."""
    raw = io.BytesIO()
    with tarfile.open(fileobj=raw, mode="w", format=tarfile.PAX_FORMAT) as tar:
        def add(name, data=None, mode=0o755):
            info = tarfile.TarInfo(name)
            info.mode = mode
            if data is None:
                info.type = tarfile.DIRTYPE
            else:
                info.size = len(data)
            tar.addfile(info, None if data is None else io.BytesIO(data))
        for folder in ("config", "etc", "etc/ssl", "etc/ssl/certs", "licenses"):
            add(folder)
        for name in ("LICENSE", "THIRD_PARTY_LICENSES.md"):  # the terms travel with the binary
            add(f"licenses/{name}", (ROOT / name).read_bytes(), 0o644)
        add("etc/ssl/certs/ca-certificates.crt", pathlib.Path(CERTIFICATES).read_bytes(), 0o644)
        add("fit-for-duty", (ROOT / f"fit-for-duty-{arch}").read_bytes())
    return raw.getvalue()


def build(out):
    (out / "blobs").mkdir(parents=True)

    def blob(kind, data, **more):
        entry = descriptor(kind, data, **more)
        (out / "blobs" / entry["digest"].removeprefix("sha256:")).write_bytes(data)
        return entry

    manifests = []
    for arch in ARCHITECTURES:
        raw = layer(arch)
        config = json.dumps({
            "architecture": arch, "os": "linux", "created": "1970-01-01T00:00:00Z",
            # Starts as root to take over /config and continues as PUID:PGID, see internal/app/droproot.go.
            "config": {"Entrypoint": ["/fit-for-duty"], "WorkingDir": "/config", "Volumes": {"/config": {}}, "ExposedPorts": {"8080/tcp": {}},
                       "Env": ["FFD_ADDR=:8080", "FFD_DB_PATH=/config/fit-for-duty.db", "PUID=1000", "PGID=1000", "TZ=Etc/UTC"],
                       "Labels": {"org.opencontainers.image.source": SOURCE, "org.opencontainers.image.licenses": "AGPL-3.0-only"}},
            "rootfs": {"type": "layers", "diff_ids": [digest(raw)]},
        }, sort_keys=True).encode()
        manifest = json.dumps({"schemaVersion": 2, "mediaType": MANIFEST, "config": blob(CONFIG, config),
                               "layers": [blob(LAYER, gzip.compress(raw, mtime=0))]}, sort_keys=True).encode()
        manifests.append(blob(MANIFEST, manifest, platform={"architecture": arch, "os": "linux"}))
    index = json.dumps({"schemaVersion": 2, "mediaType": INDEX, "manifests": manifests}, sort_keys=True).encode()
    (out / "index.json").write_bytes(index)
    print(digest(index))


def challenge(header):
    """Reads where a registry hands out tokens from the WWW-Authenticate header of its 401."""
    scheme, _, rest = header.partition(" ")
    said = dict(part.strip().split("=", 1) for part in rest.split(",") if "=" in part)
    if scheme.lower() != "bearer" or "realm" not in said:
        sys.exit(f"the registry does not hand out tokens: {header[:80]}")
    return said["realm"].strip('"'), said.get("service", "").strip('"')


def token_service(call):
    try:
        call("GET", "/v2/")
    except urllib.error.HTTPError as error:
        if error.code == 401:
            return challenge(error.headers.get("WWW-Authenticate", ""))
        raise
    sys.exit("the registry asks for no login, which this script does not expect")


def push(out, tags):
    basic = base64.b64encode(f"{os.environ['REGISTRY_USER']}:{os.environ['REGISTRY_TOKEN']}".encode()).decode()

    def call(method, url, data=None, **headers):
        request = urllib.request.Request(urllib.parse.urljoin(f"https://{REGISTRY}", url), data, method=method,
                                         headers={k.replace("_", "-"): v for k, v in headers.items()})
        return urllib.request.urlopen(request, timeout=120)

    realm, service = token_service(call)
    query = urllib.parse.urlencode({"service": service, "scope": f"repository:{REPOSITORY}:push,pull"})
    answer = json.load(call("GET", f"{realm}?{query}", Authorization="Basic " + basic))
    bearer = "Bearer " + (answer.get("token") or answer["access_token"])
    base = f"/v2/{REPOSITORY}"

    def upload(entry):
        try:
            call("HEAD", f"{base}/blobs/{entry['digest']}", Authorization=bearer)
            return
        except urllib.error.HTTPError as error:
            if error.code != 404:
                raise
        place = call("POST", f"{base}/blobs/uploads/", b"", Authorization=bearer).headers["Location"]
        place += ("&" if "?" in place else "?") + urllib.parse.urlencode({"digest": entry["digest"]})
        call("PUT", place, read(entry), Authorization=bearer, Content_Type="application/octet-stream")

    def read(entry):
        return (out / "blobs" / entry["digest"].removeprefix("sha256:")).read_bytes()

    def publish(kind, data, reference):
        call("PUT", f"{base}/manifests/{reference}", data, Authorization=bearer, Content_Type=kind)
        if call("GET", f"{base}/manifests/{reference}", Authorization=bearer, Accept=kind).read() != data:
            sys.exit("the registry returned a different manifest")

    index = (out / "index.json").read_bytes()
    for entry in json.loads(index)["manifests"]:
        manifest = read(entry)
        parts = json.loads(manifest)
        for part in (parts["config"], *parts["layers"]):
            upload(part)
        publish(MANIFEST, manifest, entry["digest"])
    for tag in tags:
        publish(INDEX, index, tag)
        print(f"{REGISTRY}/{REPOSITORY}:{tag}@{digest(index)}")


if __name__ == "__main__":
    match sys.argv[1:]:
        case ["build", out]:
            build(pathlib.Path(out))
        case ["push", out, *tags] if tags:
            push(pathlib.Path(out), tags)
        case _:
            sys.exit(__doc__)
