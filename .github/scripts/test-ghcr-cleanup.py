import importlib.util
from datetime import datetime, timedelta, timezone
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("cleanup", Path(__file__).with_name("ghcr-cleanup.py"))
cleanup = importlib.util.module_from_spec(spec)
spec.loader.exec_module(cleanup)

NOW = datetime(2026, 12, 24, tzinfo=timezone.utc)
MANIFEST = {"mediaType": "application/vnd.oci.image.manifest.v1+json"}


def digest(n):
    return f"sha256:{n:064x}"


def version(n, days=60, tags=(), updated_days=None):
    return {
        "id": n,
        "name": digest(n),
        "created_at": (NOW - timedelta(days=days)).isoformat(),
        "updated_at": (NOW - timedelta(days=days if updated_days is None else updated_days)).isoformat(),
        "metadata": {"container": {"tags": list(tags)}},
    }


def sha(n):
    return f"{n:040x}"


def index(*children):
    return {
        "mediaType": "application/vnd.oci.image.index.v1+json",
        "manifests": [{"digest": digest(n)} for n in children],
    }


class CleanupTest(unittest.TestCase):
    def test_retention_and_manifest_graph(self):
        entries = [
            version(1, tags=[sha(1), "develop"]),
            version(2, tags=[sha(2), "v1.2.3"]),
            version(3, tags=["latest"]),
            version(4, tags=["unknown-legacy"]),
            version(5),  # referenced by develop
            version(6),  # transitive child of develop
            version(7),  # OCI artifact referring to a retained subject
            version(8),  # old orphan
            version(9, days=7),  # recent orphan
            version(10, tags=[sha(10)]),  # protected by release digest
            version(11, tags=[sha(11)], updated_days=2),
            version(12, days=30),  # boundary, keep
            version(13, tags=[sha(13)]),  # old sha, candidate
            *[version(n, days=40, tags=[sha(n)]) for n in range(20, 26)],
        ]
        manifests = {digest(v["id"]): MANIFEST for v in entries}
        manifests[digest(1)] = index(5)
        manifests[digest(5)] = index(6)
        manifests[digest(7)] = {**MANIFEST, "subject": {"digest": digest(6)}}
        report = cleanup.classify(entries, {digest(10)}, manifests.__getitem__, NOW)
        self.assertEqual(report["scan_status"], "complete")
        rows = report["versions"]
        by_id = {v["id"]: v for v in rows}
        self.assertEqual({r["id"] for r in rows if r["decision"] == "candidate"}, {8, 13, 20})
        self.assertEqual(by_id[5]["reason"], "referenced-manifest")
        self.assertEqual(by_id[6]["reason"], "referenced-manifest")
        self.assertEqual(by_id[7]["reason"], "referenced-manifest")
        self.assertEqual(by_id[10]["reason"], "release-digest")
        self.assertEqual(by_id[11]["reason"], "retention-period")

    def test_recent_untagged_index_protects_old_child(self):
        report = cleanup.classify(
            [version(1, days=2), version(2)],
            set(),
            {digest(1): index(2), digest(2): MANIFEST}.__getitem__,
            NOW,
        )
        self.assertTrue(all(r["decision"] == "keep" for r in report["versions"]))

    def test_unknown_manifest_fails_closed(self):
        report = cleanup.classify([version(1)], set(), lambda _: {"mediaType": "unknown"}, NOW)
        self.assertEqual(report["scan_status"], "blocked")
        self.assertEqual(report["versions"][0]["decision"], "blocked")
        self.assertEqual(report["manifest_errors"][0]["digest"], digest(1))

    def test_missing_child_fails_closed(self):
        report = cleanup.classify(
            [version(1, tags=["latest"]), version(3)],
            set(),
            {digest(1): index(2), digest(3): MANIFEST}.__getitem__,
            NOW,
        )
        self.assertEqual(report["scan_status"], "blocked")
        self.assertEqual({r["decision"] for r in report["versions"]}, {"keep", "blocked"})
        self.assertEqual(report["manifest_errors"][0]["digest"], digest(2))

    def test_release_digest_extraction(self):
        image = "ghcr.io/owner/package"
        releases = [
            {"body": f"Image: {image}@{digest(1)}"},
            {"body": f"Image: ghcr.io/owner/other@{digest(2)}"},
            {"body": None},
        ]
        self.assertEqual(cleanup.release_digests(releases, image), {digest(1)})


if __name__ == "__main__":
    unittest.main()
