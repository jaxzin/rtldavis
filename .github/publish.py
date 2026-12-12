"""CI-only immutable commit release; never contains deployment configuration."""
import hashlib
import json
import os
from pathlib import Path
from urllib.error import HTTPError
from urllib.request import Request, urlopen

repo = os.environ["GITHUB_REPOSITORY"]
sha = os.environ["GITHUB_SHA"]
tag = "decoder-" + sha
base = "https://api.github.com/repos/" + repo
headers = {"Authorization": "Bearer " + os.environ["GH_TOKEN"], "Accept": "application/vnd.github+json"}

def request(url, data=None, content_type="application/json"):
    h = dict(headers, **{"Content-Type": content_type})
    with urlopen(Request(url, data=data, headers=h), timeout=60) as r:
        return r.read()

try:
    release = json.loads(request(base + "/releases/tags/" + tag))
except HTTPError as e:
    if e.code != 404:
        raise RuntimeError("Release lookup failed") from None
    release = json.loads(request(base + "/releases", json.dumps({
        "tag_name": tag, "target_commitish": sha, "name": "Receiver " + sha[:12],
        "prerelease": True, "body": "Linux ARM64 binary built and tested in CI. Requires Debian 12 compatible libc and librtlsdr.so.0."
    }).encode()))

binary = Path("/tmp/rtldavis-linux-arm64").read_bytes()
digest = hashlib.sha256(binary).hexdigest()
assets = {a["name"]: a for a in release["assets"]}
for name, data in {"rtldavis-linux-arm64": binary, "SHA256SUMS": (digest + "  rtldavis-linux-arm64\n").encode()}.items():
    if name in assets:
        with urlopen(assets[name]["browser_download_url"], timeout=60) as r:
            if r.read() != data:
                raise RuntimeError("Existing release asset differs; refusing replacement")
    else:
        request(release["upload_url"].split("{")[0] + "?name=" + name, data, "application/octet-stream")
print("Published", tag, "sha256=" + digest)
