#!/usr/bin/env python3
"""Report GHCR cleanup candidates. This command never deletes package versions."""

import argparse
from collections import Counter, defaultdict
from datetime import datetime, timedelta, timezone
import json
import os
import re
import subprocess
import sys

DIGEST = re.compile(r"sha256:[0-9a-f]{64}")
SHA_TAG = re.compile(r"[0-9a-f]{40}")
INDEX_TYPES = {
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
}
MANIFEST_TYPES = {
    "application/vnd.oci.image.manifest.v1+json",
    "application/vnd.docker.distribution.manifest.v2+json",
    "application/vnd.oci.artifact.manifest.v1+json",
}


def run_json(*args):
    return json.loads(subprocess.check_output(args, text=True))


def github_pages(path):
    pages = run_json("gh", "api", "--paginate", "--slurp", path)
    if not isinstance(pages, list) or any(not isinstance(page, list) for page in pages):
        raise ValueError("Unexpected GitHub pagination response")
    return [entry for page in pages for entry in page]


def parse_time(value):
    date = datetime.fromisoformat(value.replace("Z", "+00:00"))
    if date.tzinfo is None:
        raise ValueError("Package version timestamp has no timezone")
    return date


def version_info(entry):
    digest = entry["name"]
    tags = entry["metadata"]["container"]["tags"]
    if not DIGEST.fullmatch(digest) or not isinstance(tags, list):
        raise ValueError(f"Unexpected package version format: {entry['id']}")
    if any(not isinstance(tag, str) or not tag for tag in tags):
        raise ValueError(f"Unexpected package version tags: {entry['id']}")
    created = parse_time(entry["created_at"])
    updated = parse_time(entry["updated_at"])
    return {
        "id": entry["id"],
        "digest": digest,
        "tags": tags,
        "created": created,
        "changed": max(created, updated),
    }


def release_digests(releases, image):
    pattern = re.compile(re.escape(image) + r"@(sha256:[0-9a-f]{64})(?![0-9a-f])")
    return {
        digest
        for release in releases
        for digest in pattern.findall(release.get("body") or "")
    }


def manifest_graph(digests, inspect):
    """Collect index children plus subject/referrer relations from registry manifests."""
    edges = defaultdict(set)
    pending = set(digests)
    visited = set()
    blockers = []
    while pending:
        digest = min(pending)
        pending.remove(digest)
        if digest in visited:
            continue
        visited.add(digest)
        try:
            manifest = inspect(digest)
            media_type = manifest.get("mediaType")
            if media_type not in INDEX_TYPES | MANIFEST_TYPES:
                raise ValueError(f"Unrecognized manifest media type: {media_type}")
            if media_type in INDEX_TYPES:
                descriptors = manifest["manifests"]
                if not isinstance(descriptors, list) or not descriptors:
                    raise ValueError("Invalid image index")
                for descriptor in descriptors:
                    child = descriptor["digest"]
                    if not DIGEST.fullmatch(child):
                        raise ValueError("Invalid child digest")
                    edges[digest].add(child)
                    pending.add(child)
            if "subject" in manifest:
                subject = manifest["subject"]["digest"]
                if not DIGEST.fullmatch(subject):
                    raise ValueError("Invalid subject digest")
                # Keep an artifact whenever its subject is kept, and vice versa.
                edges[digest].add(subject)
                edges[subject].add(digest)
                pending.add(subject)
        except (ValueError, KeyError, TypeError, AttributeError, subprocess.CalledProcessError) as exc:
            # A partial graph must never authorize deletion. Continue collecting
            # diagnostics for the inventory report, not deletion candidates.
            blockers.append({"digest": digest, "error": str(exc)})
    return edges, blockers


def classify(entries, releases, inspect, now, keep_days=30, keep_latest=5):
    versions = [version_info(entry) for entry in entries]
    digests = {v["digest"] for v in versions}
    if len(digests) != len(versions) or len({v["id"] for v in versions}) != len(versions):
        raise ValueError("Duplicate package version IDs or digests")
    reasons = {}
    cutoff = now - timedelta(days=keep_days)

    sha_only = [v for v in versions if v["tags"] and all(SHA_TAG.fullmatch(t) for t in v["tags"])]
    newest_sha = {
        v["digest"] for v in sorted(sha_only, key=lambda v: (v["created"], v["id"]), reverse=True)[:keep_latest]
    }
    for version in versions:
        digest, tags = version["digest"], version["tags"]
        if digest in releases:
            reasons[digest] = "release-digest"
        elif any(not SHA_TAG.fullmatch(tag) for tag in tags):
            reasons[digest] = "protected-tag"
        elif digest in newest_sha:
            reasons[digest] = "recent-sha-generation"
        elif version["changed"] >= cutoff:
            reasons[digest] = "retention-period"

    # Inspect every listed version, including potential orphan manifests. A
    # retained OCI subject can have untagged artifact/referrer manifests.
    edges, blockers = manifest_graph(digests | releases, inspect)
    pending = list(reasons.keys() | releases)
    visited = set()
    while pending:
        digest = pending.pop()
        if digest in visited:
            continue
        visited.add(digest)
        for child in edges[digest]:
            if child in digests and child not in reasons:
                reasons[child] = "referenced-manifest"
            pending.append(child)

    rows = [
        {
            "id": v["id"],
            "digest": v["digest"],
            "tags": v["tags"],
            "created_at": v["created"].isoformat(),
            "updated_at_or_created_at": v["changed"].isoformat(),
            "decision": "keep" if v["digest"] in reasons else "candidate",
            "reason": reasons.get(v["digest"], "expired-sha-only" if v["tags"] else "expired-unreferenced-untagged"),
        }
        for v in sorted(versions, key=lambda v: (v["created"], v["id"]), reverse=True)
    ]
    if blockers:
        for row in rows:
            if row["decision"] == "candidate":
                row["preliminary_reason"] = row["reason"]
                row["decision"] = "blocked"
                row["reason"] = "manifest-scan-incomplete"
    return {"scan_status": "blocked" if blockers else "complete", "manifest_errors": blockers, "versions": rows}


def print_summary(package, report):
    results = report["versions"]
    counts = Counter(row["reason"] for row in results)
    lines = [
        f"## GHCR Dry Run: {package}",
        "",
        f"- Scan status: {report['scan_status']}",
        f"- Total: {len(results)}",
        f"- Keep: {sum(row['decision'] == 'keep' for row in results)}",
        f"- Candidates: {sum(row['decision'] == 'candidate' for row in results)}",
        f"- Blocked: {sum(row['decision'] == 'blocked' for row in results)}",
        f"- Manifest errors: {len(report['manifest_errors'])}",
        "- No package versions were deleted.",
        "",
        "| Reason | Count |",
        "| --- | ---: |",
        *[f"| {reason} | {count} |" for reason, count in sorted(counts.items())],
        "",
        "| Candidate ID | Digest | Tags | Reason |",
        "| --- | --- | --- | --- |",
    ]
    for row in results:
        if row["decision"] == "candidate":
            # Only validated SHA tags or an empty list may be candidates.
            lines.append(f"| {row['id']} | `{row['digest']}` | {', '.join(row['tags']) or '(none)'} | {row['reason']} |")
    if report["manifest_errors"]:
        lines.extend(["", "**Deletion blocked: manifest graph is incomplete.**", "", "| Unresolved digest | Listed version ID |", "| --- | --- |"])
        version_ids = {row["digest"]: row["id"] for row in results}
        for error in report["manifest_errors"]:
            lines.append(f"| `{error['digest']}` | {version_ids.get(error['digest'], '(not listed)')} |")
    summary = "\n".join(lines) + "\n"
    print(summary)
    if path := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(path, "a", encoding="utf-8") as f:
            f.write(summary)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", help="GHCR container package name")
    args = parser.parse_args()
    repo = os.environ["GITHUB_REPOSITORY"]
    owner = repo.split("/")[0]
    package = args.package
    if not re.fullmatch(r"[a-z0-9_.-]+", package):
        raise ValueError("Invalid package name")
    image = f"ghcr.io/{owner}/{package}"
    entries = github_pages(f"/users/{owner}/packages/container/{package}/versions?per_page=100&state=active")
    releases = release_digests(github_pages(f"/repos/{repo}/releases?per_page=100"), image)

    def inspect(digest):
        return run_json("docker", "buildx", "imagetools", "inspect", "--raw", f"{image}@{digest}")

    results = classify(entries, releases, inspect, datetime.now(timezone.utc))
    print_summary(package, results)
    with open(f"ghcr-cleanup-{package}.json", "w", encoding="utf-8") as f:
        json.dump(results, f, indent=2)
        f.write("\n")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
        print(f"GHCR cleanup scan failed: {exc}", file=sys.stderr)
        sys.exit(1)
