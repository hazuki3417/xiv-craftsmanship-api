"""Fast tests of artifact validation and Compose lifecycle (Docker not required)."""

import argparse
import gzip
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import run
from verify import expected_counts, read_json, selected_cases, verify_artifact, verify_case

CONFIG = read_json(Path(__file__).parent / "config.json")
SMALL = {**CONFIG, "rate": 2, "warmup_seconds": 1, "measurement_seconds": 2}
STAMP = "2026-12-23T03:00:00.000000000Z"
SHA = "a" * 40
DIGEST = "sha256:" + "b" * 64


def points(case, config):
    for phase, iterations in expected_counts(config).items():
        tags = {"case_id": case, "phase": phase}
        if phase != "preflight":
            tags["scenario"] = phase
        for _ in range(iterations):
            metrics = {"http_reqs": 1, "http_req_duration": 1.2, "http_req_waiting": 1.0,
                       "http_req_failed": 0, "checks": 1}
            if phase != "preflight":
                metrics.update(iterations=1, iteration_duration=2.0, data_sent=100, data_received=200)
            for metric, value in metrics.items():
                yield {"type": "Point", "metric": metric, "data": {
                    "time": STAMP, "value": value,
                    "tags": {**tags, **({"status": "200"} if metric.startswith("http_") else {})}}}


def write_raw(path, rows):
    with gzip.open(path, "wt", encoding="utf-8") as stream:
        for row in rows:
            stream.write(json.dumps(row) + "\n")


class ArtifactTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.raw = self.root / "raw"
        self.raw.mkdir()
        self.path = self.raw / "C04.json.gz"

    def assert_invalid(self, rows, message):
        write_raw(self.path, rows)
        with self.assertRaisesRegex(ValueError, message):
            verify_case(self.path, "C04", SMALL)

    def test_valid_and_warmup_exclusion(self):
        write_raw(self.path, points("C04", SMALL))
        self.assertEqual(verify_case(self.path, "C04", SMALL), 4)

    def test_case_selection(self):
        self.assertEqual(selected_cases(CONFIG, "all"), ["C04", "C05", "C06", "R01", "R04-iron", "R03-chair"])
        self.assertEqual(selected_cases(CONFIG, "recipe"), ["R01", "R04-iron", "R03-chair"])
        with self.assertRaises(ValueError):
            selected_cases({**SMALL, "cases": {"search": ["../escape"]}}, "search")

    def test_missing_request(self):
        rows = list(points("C04", SMALL))
        rows.pop(next(i for i, r in enumerate(rows) if r["metric"] == "http_reqs"
                      and r["data"]["tags"]["phase"] == "measurement"))
        self.assert_invalid(rows, "measurement http_reqs")

    def test_missing_preflight(self):
        self.assert_invalid([r for r in points("C04", SMALL)
                             if r["data"]["tags"]["phase"] != "preflight"], "preflight")

    def test_failed_check_http_failure_and_drop(self):
        for metric, value, message in (("checks", 0, "failed check"), ("http_req_failed", 1, "failed HTTP")):
            with self.subTest(metric=metric):
                rows = list(points("C04", SMALL))
                next(r for r in rows if r["metric"] == metric)["data"]["value"] = value
                self.assert_invalid(rows, message)
        self.assert_invalid([*points("C04", SMALL), {"type": "Point", "metric": "dropped_iterations",
                            "data": {"value": 1}}], "dropped iterations")

    def test_bad_tag(self):
        rows = list(points("C04", SMALL))
        rows[0]["data"]["tags"]["case_id"] = "C05"
        self.assert_invalid(rows, "invalid case/phase tag")

    def test_bad_scenario(self):
        rows = list(points("C04", SMALL))
        next(r for r in rows if r["data"]["tags"]["phase"] == "warmup")["data"]["tags"]["scenario"] = "measurement"
        self.assert_invalid(rows, "scenario tag")

    def test_wrong_status(self):
        rows = list(points("C04", SMALL))
        rows[0]["data"]["tags"]["status"] = "500"
        self.assert_invalid(rows, "HTTP status")

    def test_missing_byte_metric(self):
        self.assert_invalid([r for r in points("C04", SMALL) if r["metric"] != "data_received"],
                            "missing data_received")

    def test_truncated_gzip(self):
        write_raw(self.path, points("C04", SMALL))
        self.path.write_bytes(self.path.read_bytes()[:-5])
        with self.assertRaises((EOFError, OSError)):
            verify_case(self.path, "C04", SMALL)

    def test_full_artifact(self):
        cases = selected_cases(SMALL, "search")
        for case in cases:
            write_raw(self.raw / f"{case}.json.gz", points(case, SMALL))
        metadata = {"schema_version": 1, "status": "success", "config": SMALL, "target": "search",
                    "cases": [{"id": c, "method": "GET", "status": 200, "path": "/craft"} for c in cases],
                    "completed_cases": cases, "measurement_sha": SHA, "api_sha": SHA, "db_sha": SHA,
                    "fixture_sha256": "c" * 64, "started_at": STAMP, "finished_at": STAMP,
                    "environment": {"docker": {}}, "k6_version": "k6 v2.4.0",
                    "images": {name: {"id": DIGEST, "repo_digests": ["grafana/k6@" + DIGEST]}
                               for name in ("k6", "api", "db")}}
        path = self.root / "metadata.json"
        path.write_text(json.dumps(metadata))
        self.assertEqual(verify_artifact(self.root), dict.fromkeys(cases, 4))
        metadata["status"] = "failed"
        path.write_text(json.dumps(metadata))
        with self.assertRaisesRegex(ValueError, "did not complete"):
            verify_artifact(self.root)
        metadata["status"] = "success"
        path.write_text(json.dumps(metadata))
        (self.raw / "C05.json.gz").unlink()
        with self.assertRaisesRegex(ValueError, "missing or unexpected raw"):
            verify_artifact(self.root)


class LifecycleTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.api = self.root / "api"
        self.db = self.root / "db"
        self.api.mkdir()
        self.db.mkdir()
        self.output = self.root / "output"
        self.args = argparse.Namespace(api_source=self.api, fixture_db=self.db, output=self.output,
                                       api_commit=SHA, target="search", project="api-performance-test")
        self.commands = []
        self.failure = None
        self.db_sha = read_json(run.CONTRACT / "baseline.json")["db"]

    def fake_capture(self, cmd, env=None):
        if "config" in cmd:
            return json.dumps({"services": {"k6": {"image": "grafana/k6:2.4.0"}}})
        if "ps" in cmd:
            return "container"
        if "inspect" in cmd:
            return DIGEST
        if "version" in cmd:
            return "k6 v2.4.0"
        raise AssertionError(cmd)

    def fake_logged(self, cmd, path, env=None):
        self.commands.append(cmd)
        path.write_text("test log")
        if self.failure and self.failure in cmd:
            raise RuntimeError("simulated failure")
        if "PERF_CASE=C04" in cmd or "PERF_CASE=C05" in cmd or "PERF_CASE=C06" in cmd:
            case = next(s.split("=")[1] for s in cmd if s.startswith("PERF_CASE="))
            write_raw(self.output / "raw" / f"{case}.json.gz", points(case, CONFIG))

    def execute(self, collision=False):
        with patch.object(run, "clean_revision", side_effect=lambda p: self.db_sha if p == self.db else SHA), \
             patch.object(run, "environment_info", return_value={"docker": {"cpu": 2}}), \
             patch.object(run, "from_references", return_value=["FROM example"]), \
             patch.object(run, "image_info", return_value={"id": DIGEST, "repo_digests": ["grafana/k6@" + DIGEST]}), \
             patch.object(run, "capture", side_effect=self.fake_capture), \
             patch.object(run, "logged", side_effect=self.fake_logged), \
             patch.object(run, "ensure_unused", side_effect=ValueError("project exists") if collision else None), \
             patch.dict(run.os.environ, {"GITHUB_ACTIONS": "false"}):
            run.run(self.args)

    def test_success_and_cleanup(self):
        self.execute()
        self.assertEqual(read_json(self.output / "metadata.json")["status"], "success")
        self.assertEqual(verify_artifact(self.output), dict.fromkeys(selected_cases(CONFIG, "search"), 300))
        self.assertIn("down", self.commands[-1])
        self.assertIn("--volumes", self.commands[-1])
        actual = [cmd for cmd in self.commands if any(a.startswith("PERF_CASE=") for a in cmd)]
        self.assertEqual(len(actual), 3)
        self.assertTrue(all("--pull" in c and "never" in c for c in actual))

    def test_startup_failure_collects_logs_and_cleans(self):
        self.failure = "up"
        with self.assertRaises(RuntimeError):
            self.execute()
        self.assertEqual(read_json(self.output / "metadata.json")["status"], "failed")
        self.assertIn("logs", self.commands[-2])
        self.assertIn("down", self.commands[-1])

    def test_measurement_failure_collects_logs_and_cleans(self):
        self.failure = "run"
        with self.assertRaises(RuntimeError):
            self.execute()
        metadata = read_json(self.output / "metadata.json")
        self.assertEqual(metadata["status"], "failed")
        self.assertEqual(metadata["completed_cases"], [])
        self.assertIn("logs", self.commands[-2])
        self.assertIn("down", self.commands[-1])

    def test_output_collision_preserves_previous_data(self):
        self.output.mkdir()
        (self.output / "keep").write_text("existing data")
        with self.assertRaises(FileExistsError):
            self.execute()
        self.assertEqual(self.commands, [])
        self.assertEqual((self.output / "keep").read_text(), "existing data")

    def test_cleanup_failure_invalidates_artifact(self):
        self.failure = "down"
        with self.assertRaises(RuntimeError):
            self.execute()
        self.assertEqual(read_json(self.output / "metadata.json")["status"], "failed")

    def test_collision_does_not_remove_existing_project(self):
        with self.assertRaisesRegex(RuntimeError, "project exists"):
            self.execute(collision=True)
        self.assertEqual(self.commands, [])
        self.assertEqual(read_json(self.output / "metadata.json")["status"], "failed")


if __name__ == "__main__":
    unittest.main()
