#!/usr/bin/env python3
import base64
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

IMAGE = os.environ["IMAGE"]
SHA = os.environ["RELEASE_SHA"]
TOKEN = os.environ["GH_TOKEN"]
if not re.fullmatch(r"ghcr\.io/[a-z0-9_.-]+/[a-z0-9_.-]+", IMAGE):
    raise SystemExit("Invalid GHCR image")
if not re.fullmatch(r"[0-9a-f]{40}", SHA):
    raise SystemExit("Invalid source SHA")
repo = IMAGE.split("/", 1)[1]
auth = base64.b64encode(f"{os.environ['GITHUB_ACTOR']}:{TOKEN}".encode()).decode()
url = "https://ghcr.io/token?" + urllib.parse.urlencode(
    {"service": "ghcr.io", "scope": f"repository:{repo}:pull"}
)
with urllib.request.urlopen(urllib.request.Request(url, headers={"Authorization": "Basic " + auth}), timeout=30) as response:
    bearer = json.load(response)["token"]
headers = {"Authorization": "Bearer " + bearer, "Accept": ", ".join([
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
    "application/vnd.oci.image.manifest.v1+json",
    "application/vnd.docker.distribution.manifest.v2+json",
])}

def get(kind, ref, missing_ok=False):
    request = urllib.request.Request(f"https://ghcr.io/v2/{repo}/{kind}/{ref}", headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.load(response), response.headers.get("Docker-Content-Digest", "")
    except urllib.error.HTTPError as exc:
        if exc.code == 404 and missing_ok:
            return None, ""
        raise

def inspect(ref):
    manifest, digest = get("manifests", ref, True)
    if manifest is None:
        return ""
    if not re.fullmatch(r"sha256:[0-9a-f]{64}", digest):
        raise SystemExit("Invalid registry digest")
    if "manifests" in manifest:
        matches = [m for m in manifest["manifests"]
                   if m.get("platform", {}).get("os") == "linux"
                   and m.get("platform", {}).get("architecture") == "amd64"]
        if len(matches) != 1:
            raise SystemExit("Expected one linux/amd64 image")
        manifest, _ = get("manifests", matches[0]["digest"])
    config, _ = get("blobs", manifest["config"]["digest"])
    if config.get("os") != "linux" or config.get("architecture") != "amd64":
        raise SystemExit("Unexpected image platform")
    labels = config.get("config", {}).get("Labels") or {}
    if labels.get("org.opencontainers.image.revision") != SHA:
        raise SystemExit("Image revision does not match release commit")
    if labels.get("org.opencontainers.image.source") != "https://github.com/" + os.environ["GITHUB_REPOSITORY"]:
        raise SystemExit("Image source does not match repository")
    return digest

if __name__ == "__main__":
    print(inspect(sys.argv[1]))
