#!/usr/bin/env python3
"""Report GHCR cleanup candidates and optionally delete explicitly approved versions."""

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
    references = defaultdict(list)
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
                    references[child].append({
                        "source_digest": digest,
                        "relationship": "index-child",
                        "media_type": descriptor.get("mediaType"),
                        "platform": descriptor.get("platform"),
                        "reference_type": descriptor.get("annotations", {}).get("vnd.docker.reference.type"),
                    })
                    pending.add(child)
            if "subject" in manifest:
                subject = manifest["subject"]["digest"]
                if not DIGEST.fullmatch(subject):
                    raise ValueError("Invalid subject digest")
                # Keep an artifact whenever its subject is kept, and vice versa.
                edges[digest].add(subject)
                edges[subject].add(digest)
                references[subject].append({
                    "source_digest": digest,
                    "relationship": "subject",
                    "media_type": manifest["subject"].get("mediaType"),
                })
                pending.add(subject)
        except (ValueError, KeyError, TypeError, AttributeError, subprocess.CalledProcessError) as exc:
            # A partial graph must never authorize deletion. Continue collecting
            # diagnostics for the inventory report, not deletion candidates.
            blockers.append({"digest": digest, "error": str(exc)})
    for blocker in blockers:
        blocker["references"] = references[blocker["digest"]]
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
    by_digest = {row["digest"]: row for row in rows}
    for blocker in blockers:
        blocker["release_digest"] = blocker["digest"] in releases
        blocker["reachable_from_retained"] = blocker["digest"] in visited
        for reference in blocker["references"]:
            source = reference["source_digest"]
            row = by_digest.get(source)
            reference["source_tags"] = row["tags"] if row else []
            reference["source_retained"] = source in visited
    if blockers:
        for row in rows:
            if row["decision"] == "candidate":
                row["preliminary_reason"] = row["reason"]
                row["decision"] = "blocked"
                row["reason"] = "manifest-scan-incomplete"
    return {"scan_status": "blocked" if blockers else "complete", "manifest_errors": blockers, "versions": rows, "edges": {k: sorted(v) for k, v in edges.items()}}


def print_summary(package, report, deleted=False):
    results = report["versions"]
    counts = Counter(row["reason"] for row in results)
    lines = [
        f"## GHCR {'Post-deletion scan' if deleted else 'Dry Run'}: {package}",
        "",
        f"- Scan status: {report['scan_status']}",
        f"- Total: {len(results)}",
        f"- Keep: {sum(row['decision'] == 'keep' for row in results)}",
        f"- Candidates: {sum(row['decision'] == 'candidate' for row in results)}",
        f"- Blocked: {sum(row['decision'] == 'blocked' for row in results)}",
        f"- Manifest errors: {len(report['manifest_errors'])}",
        "- Approved deletion completed." if deleted else "- No package versions were deleted.",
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
        lines.extend(["", "### Unresolved manifest references", "", "| Missing digest | Source digest | Source tags | Retained source | Relationship | Platform | Reference type |", "| --- | --- | --- | --- | --- | --- | --- |"])
        for error in report["manifest_errors"]:
            for ref in error["references"]:
                platform = ref.get("platform") or {}
                platform_name = "/".join(str(platform.get(k, "")) for k in ("os", "architecture")).strip("/")
                lines.append(f"| `{error['digest']}` | `{ref['source_digest']}` | {', '.join(ref['source_tags']) or '(none)'} | {ref['source_retained']} | {ref['relationship']} | {platform_name or '-'} | {ref.get('reference_type') or '-'} |")
            if error["release_digest"]:
                lines.append(f"| `{error['digest']}` | (GitHub Release) | - | True | release | - | - |")
    summary = "\n".join(lines) + "\n"
    print(summary)
    if path := os.environ.get("GITHUB_STEP_SUMMARY"):
        with open(path, "a", encoding="utf-8") as f:
            f.write(summary)



def deletion_order(report, approved):
    if report["scan_status"] != "complete":
        raise ValueError("Incomplete manifest scan")
    candidates = {r["id"]: r for r in report["versions"] if r["decision"] == "candidate"}
    if not approved or not set(approved) <= candidates.keys():
        raise ValueError("Approved IDs are not all current candidates")
    pending = {candidates[i]["digest"]: i for i in approved}
    edges = report["edges"]
    order = []
    removed = set()
    while pending:
        # Any incoming reference from a manifest not yet removed blocks deletion.
        # Subject/referrer cycles are deliberately not deleted automatically.
        ready = sorted(d for d in pending if not any(
            d in children and source not in removed
            for source, children in edges.items()
        ))
        if not ready:
            raise ValueError("Deletion would leave a reference or a reference cycle")
        for d in ready:
            order.append(pending.pop(d))
            removed.add(d)
    return order


def delete_approved(scan, delete, approved, record):
    initial = scan()
    order = deletion_order(initial, approved)
    expected = {r["id"]: r for r in initial["versions"]}
    for i, version_id in enumerate(order):
        current = scan()
        remaining = order[i:]
        fresh = deletion_order(current, remaining)
        if fresh[0] != version_id:
            raise ValueError("Deletion order changed")
        actual = {r["id"]: r for r in current["versions"]}
        if any(actual[v] != expected[v] for v in remaining):
            raise ValueError("Approved version metadata changed")
        record("attempting", version_id)
        delete(version_id)
        record("deleted", version_id)
    final = scan()
    if final["scan_status"] != "complete" or any(
        r["id"] in approved for r in final["versions"]
    ):
        raise ValueError("Post-deletion verification failed")
    return final


def automatic_ids(report):
    if report["scan_status"] != "complete":
        raise ValueError("Incomplete manifest scan")
    ids = [r["id"] for r in report["versions"] if r["decision"] == "candidate"]
    if not ids:
        return []
    # Validate the full graph before limiting the batch; a prefix is safe.
    return deletion_order(report, ids)[:100]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", help="GHCR container package name")
    parser.add_argument("--delete-ids", help="Explicit comma-separated approved version IDs")
    parser.add_argument("--delete-all", action="store_true", help="Delete current policy candidates")
    args = parser.parse_args()
    if args.delete_all and args.delete_ids is not None:
        raise ValueError("Choose one deletion mode")
    repo = os.environ["GITHUB_REPOSITORY"]
    owner = repo.split("/")[0]
    package = args.package
    if not re.fullmatch(r"[a-z0-9_.-]+", package):
        raise ValueError("Invalid package name")
    image = f"ghcr.io/{owner}/{package}"
    endpoint = f"/users/{owner}/packages/container/{package}/versions"

    def inspect(digest):
        return run_json("docker", "buildx", "imagetools", "inspect", "--raw", f"{image}@{digest}")

    def scan():
        entries = github_pages(f"{endpoint}?per_page=100&state=active")
        releases = release_digests(github_pages(f"/repos/{repo}/releases?per_page=100"), image)
        return classify(entries, releases, inspect, datetime.now(timezone.utc))

    if args.delete_ids is not None or args.delete_all:
        if os.environ.get("GITHUB_EVENT_NAME") not in {"workflow_dispatch", "schedule"} or os.environ.get("GITHUB_REF") != "refs/heads/develop":
            raise ValueError("Deletion requires develop and manual or scheduled execution")
        if args.delete_all:
            approved = automatic_ids(scan())
        else:
            if not re.fullmatch(r"[1-9][0-9]*(,[1-9][0-9]*)*", args.delete_ids):
                raise ValueError("Invalid approved IDs")
            approved = list(map(int, args.delete_ids.split(",")))
        if len(approved) != len(set(approved)) or len(approved) > 100:
            raise ValueError("Duplicate IDs or more than 100 approved IDs")
        journal = []
        def record(status, version_id):
            journal.append({"status": status, "id": version_id})
            with open(f"ghcr-deletion-{package}.json", "w", encoding="utf-8") as f:
                json.dump(journal, f, indent=2)
            line = f"GHCR deletion {status}: {version_id}"
            print(line, flush=True)
            if path := os.environ.get("GITHUB_STEP_SUMMARY"):
                with open(path, "a", encoding="utf-8") as f:
                    f.write(line + "\\n\\n")
        if approved:
            # Legacy main/tag workflows do not share the new concurrency lock.
            # Refuse deletion until main publication workflows use it as well.
            for name in ["release.yml"] + (["publish-scraping-tool.yml"] if package.endswith("-scraping") else []):
                response = run_json("gh", "api", f"/repos/{repo}/contents/.github/workflows/{name}?ref=main")
                import base64
                source = base64.b64decode(response["content"]).decode("utf-8")
                if not re.search(r"(?m)^  group: ghcr-mutation\s*$", source):
                    raise ValueError(f"Publication lock not deployed to main: {name}")
            results = delete_approved(scan, lambda v: subprocess.check_call(["gh", "api", "--method", "DELETE", f"{endpoint}/{v}"]), approved, record)
        else:
            results = scan()
            if results["scan_status"] != "complete":
                raise ValueError("Incomplete manifest scan")
        print_summary(package, results, deleted=bool(approved))
    else:
        results = scan()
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
