"""Validate k6 raw samples, not performance values; also usable on downloaded artifacts."""

import argparse
import gzip
import json
import math
import re
from collections import Counter
from datetime import datetime
from pathlib import Path

PHASES = ("preflight", "warmup", "measurement")
REQUEST_METRICS = {"http_reqs", "http_req_duration", "http_req_waiting", "http_req_failed", "checks"}
ITERATION_METRICS = {"iterations", "iteration_duration"}
BYTE_METRICS = {"data_sent", "data_received"}


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def selected_cases(config, target):
    """Preserve the fixed group and case order; reject unsafe artifact names."""
    if target not in ("all", "search", "recipe"):
        raise ValueError("unknown target")
    groups = ("search", "recipe") if target == "all" else (target,)
    cases = [case for group in groups for case in config["cases"][group]]
    if not cases or len(cases) != len(set(cases)) or any(
        not isinstance(case, str) or not re.fullmatch(r"[A-Za-z0-9_-]+", case)
        for case in cases
    ):
        raise ValueError("invalid or duplicate case IDs")
    for field in ("rate", "warmup_seconds", "measurement_seconds", "preallocated_vus",
                  "timeout_seconds", "graceful_stop_seconds"):
        if type(config[field]) is not int or config[field] < 1:
            raise ValueError(f"invalid {field}")
    if config["graceful_stop_seconds"] < config["timeout_seconds"]:
        raise ValueError("graceful stop must cover request timeout")
    return cases


def expected_counts(config):
    return {
        "preflight": 1,
        "warmup": config["rate"] * config["warmup_seconds"],
        "measurement": config["rate"] * config["measurement_seconds"],
    }


def verify_case(path, case_id, config):
    """Check every expected sample and phase, without aggregating latency."""
    counts = Counter()
    phases = expected_counts(config)
    with gzip.open(path, "rt", encoding="utf-8") as stream:
        for line in stream:
            row = json.loads(line)
            if row.get("type") == "Metric":
                continue
            if row.get("type") != "Point":
                raise ValueError(f"{case_id}: unexpected k6 record type")
            metric, data = row["metric"], row["data"]
            if metric not in REQUEST_METRICS | ITERATION_METRICS | BYTE_METRICS | {"dropped_iterations"}:
                continue
            value, tags = data["value"], data.get("tags", {})
            if type(value) not in (int, float) or not math.isfinite(value) or value < 0:
                raise ValueError(f"{case_id}: invalid {metric} value")
            # k6 may omit this metric entirely when there are no drops.
            if metric == "dropped_iterations":
                if value != 0:
                    raise ValueError(f"{case_id}: dropped iterations")
                continue
            phase = tags.get("phase")
            if metric in BYTE_METRICS and phase is None:
                # k6 emits setup/teardown I/O without scenario tags.
                continue
            if phase not in phases or tags.get("case_id") != case_id:
                raise ValueError(f"{case_id}: missing or invalid case/phase tag on {metric}")
            if phase != "preflight" and tags.get("scenario") != phase:
                raise ValueError(f"{case_id}: mismatched scenario tag")
            datetime.fromisoformat(data["time"].replace("Z", "+00:00"))
            if metric in ITERATION_METRICS and phase == "preflight":
                raise ValueError(f"{case_id}: unexpected preflight iteration")
            if metric in {"http_reqs", "iterations", "checks"} and value != 1:
                raise ValueError(f"{case_id}: failed check or invalid count: {metric}")
            if metric == "http_req_failed" and value != 0:
                raise ValueError(f"{case_id}: failed HTTP request")
            if metric.startswith("http_") and tags.get("status") != "200":
                raise ValueError(f"{case_id}: unexpected HTTP status")
            counts[phase, metric] += 1
    for phase, expected in phases.items():
        required = REQUEST_METRICS | (ITERATION_METRICS if phase != "preflight" else set())
        for metric in required:
            if counts[phase, metric] != expected:
                raise ValueError(f"{case_id}: {phase} {metric}: {counts[phase, metric]} != {expected}")
        if phase != "preflight":
            for metric in BYTE_METRICS:
                if counts[phase, metric] == 0:
                    raise ValueError(f"{case_id}: {phase} missing {metric}")
    return counts["measurement", "http_reqs"]


def verify_artifact(root):
    metadata = read_json(root / "metadata.json")
    if metadata["status"] != "success":
        raise ValueError("measurement did not complete successfully")
    if metadata["schema_version"] != 1:
        raise ValueError("unknown metadata schema")
    config = metadata["config"]
    cases = selected_cases(config, metadata["target"])
    if [case["id"] for case in metadata["cases"]] != cases or metadata["completed_cases"] != cases:
        raise ValueError("incomplete or unexpected case list")
    for key in ("measurement_sha", "api_sha", "db_sha"):
        if not re.fullmatch(r"[0-9a-f]{40}", metadata[key]):
            raise ValueError(f"invalid {key}")
    if not re.fullmatch(r"[0-9a-f]{64}", metadata["fixture_sha256"]):
        raise ValueError("invalid fixture digest")
    for service in ("api", "db", "k6"):
        image = metadata["images"][service]
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", image["id"]):
            raise ValueError(f"invalid {service} image ID")
    if not any(re.search(r"@sha256:[0-9a-f]{64}$", digest)
               for digest in metadata["images"]["k6"]["repo_digests"]):
        raise ValueError("missing k6 image digest")
    if not metadata.get("environment") or not metadata.get("k6_version"):
        raise ValueError("missing measurement metadata")
    for key in ("started_at", "finished_at"):
        datetime.fromisoformat(metadata[key])
    if any(case["method"] != "GET" or case["status"] != 200 or not case["path"].startswith("/")
           for case in metadata["cases"]):
        raise ValueError("invalid case metadata")
    files = {p.name for p in (root / "raw").iterdir()}
    if files != {f"{case}.json.gz" for case in cases}:
        raise ValueError("missing or unexpected raw files")
    return {case: verify_case(root / "raw" / f"{case}.json.gz", case, config) for case in cases}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("artifact", type=Path)
    args = parser.parse_args()
    for case, count in verify_artifact(args.artifact).items():
        print(f"{case}: {count} measured HTTP requests verified")
