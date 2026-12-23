"""Run fixed-case HTTP measurements in an isolated Docker Compose project."""

import argparse
import hashlib
import json
import os
import platform
import re
import signal
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path

sys.dont_write_bytecode = True
from verify import read_json, selected_cases, verify_artifact, verify_case

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
CONTRACT = ROOT / "tests/api-contract"
SHA = re.compile(r"[0-9a-f]{40}")
IMAGE_ID = re.compile(r"sha256:[0-9a-f]{64}")


def now():
    return datetime.now(timezone.utc).isoformat()


def capture(command, env=None):
    return subprocess.check_output(command, text=True, env=env).strip()


def logged(command, path, env=None):
    print(f"Running: {' '.join(command[:4])} (log: {path.name})", flush=True)
    with path.open("wb") as log:
        subprocess.run(command, stdout=log, stderr=subprocess.STDOUT, env=env, check=True)


def clean_revision(path):
    if Path(capture(["git", "-C", str(path), "rev-parse", "--show-toplevel"])).resolve() != path:
        raise ValueError(f"expected a repository root: {path}")
    sha = capture(["git", "-C", str(path), "rev-parse", "HEAD"])
    if not SHA.fullmatch(sha):
        raise ValueError(f"invalid checkout SHA: {path}")
    if capture(["git", "-C", str(path), "status", "--porcelain", "--untracked-files=all"]):
        raise ValueError(f"checkout is not clean: {path}")
    return sha


def cpu_model():
    path = Path("/proc/cpuinfo")
    if path.is_file():
        for line in path.read_text().splitlines():
            if line.startswith("model name") and ":" in line:
                return line.split(":", 1)[1].strip()
    return platform.processor() or None


def environment_info():
    info = json.loads(capture(["docker", "info", "--format",
        '{"cpu":{{.NCPU}},"memory_bytes":{{.MemTotal}},"os":{{json .OperatingSystem}},'
        '"architecture":{{json .Architecture}},"server_version":{{json .ServerVersion}}}']))
    return {
        "host": {"platform": platform.platform(), "architecture": platform.machine(),
                 "cpu_count": os.cpu_count(), "cpu_model": cpu_model()},
        "docker": info,
        "docker_version": capture(["docker", "version", "--format", "{{.Client.Version}}"]),
        "compose_version": capture(["docker", "compose", "version", "--short"]),
        "runner": {key: os.environ.get(key) for key in (
            "RUNNER_OS", "RUNNER_ARCH", "ImageOS", "ImageVersion", "GITHUB_RUN_ID", "GITHUB_RUN_ATTEMPT")},
    }


def from_references(path):
    """Record Dockerfile references; do not claim a mutable tag is a digest."""
    return [line.strip() for line in path.read_text().splitlines()
            if re.match(r"^\s*FROM\s", line, re.IGNORECASE)]


def image_info(reference):
    image = json.loads(capture(["docker", "image", "inspect", reference]))[0]
    if not IMAGE_ID.fullmatch(image["Id"]):
        raise ValueError("invalid Docker image ID")
    return {"id": image["Id"], "repo_digests": image.get("RepoDigests") or [],
            "architecture": image["Architecture"], "os": image["Os"]}


def ensure_unused(project):
    label = f"label=com.docker.compose.project={project}"
    for command in (["docker", "ps", "-aq"], ["docker", "network", "ls", "-q"],
                    ["docker", "volume", "ls", "-q"]):
        if capture(command + ["--filter", label]):
            raise ValueError(f"Compose project already exists: {project}")


def write_metadata(path, metadata):
    temporary = path.with_suffix(".tmp")
    temporary.write_text(json.dumps(metadata, ensure_ascii=False, indent=2) + "\n",
                         encoding="utf-8")
    temporary.replace(path)


def stop(signum, _frame):
    raise KeyboardInterrupt(f"signal {signum}")


def run(args):
    api = args.api_source.resolve(strict=True)
    db = args.fixture_db.resolve(strict=True)
    output = args.output.resolve()
    if any(output == p or output.is_relative_to(p) for p in (ROOT, api, db)):
        raise ValueError("output must be outside the measurement, API and DB checkouts")
    if not re.fullmatch(r"api-performance-[a-z0-9][a-z0-9_-]*", args.project):
        raise ValueError("project must be a unique api-performance-* name")
    # Never overwrite prior measurements or use a pre-existing Compose project.
    output.mkdir(parents=True, exist_ok=False)
    raw = output / "raw"
    diagnostics = output / "diagnostics"
    raw.mkdir()
    diagnostics.mkdir()
    metadata_path = output / "metadata.json"
    metadata = {"schema_version": 1, "status": "running", "started_at": now(),
                "target": args.target, "completed_cases": []}
    env = {**os.environ, "API_SOURCE": str(api), "FIXTURE_DB": str(db),
           "COMPOSE_PROJECT_NAME": args.project}
    compose = ["docker", "compose", "--project-name", args.project,
               "--file", str(CONTRACT / "compose.yaml"), "--profile", "test"]
    owns_project = False
    error = None
    try:
        metadata.update(measurement_sha=clean_revision(ROOT), api_sha=clean_revision(api),
                        db_sha=clean_revision(db))
        if args.api_commit and (not SHA.fullmatch(args.api_commit) or metadata["api_sha"] != args.api_commit):
            raise ValueError("API checkout differs from requested SHA")
        if os.environ.get("GITHUB_ACTIONS") == "true" and metadata["measurement_sha"] != os.environ["GITHUB_SHA"]:
            raise ValueError("measurement checkout differs from workflow SHA")
        if metadata["db_sha"] != read_json(CONTRACT / "baseline.json")["db"]:
            raise ValueError("incorrect fixed DB revision")

        config = read_json(HERE / "config.json")
        cases = selected_cases(config, args.target)
        fixture_path = CONTRACT / "fixtures/responses.json"
        fixtures = read_json(fixture_path)
        fixture_by_id = {case["id"]: case for case in fixtures}
        if len(fixture_by_id) != len(fixtures):
            raise ValueError("duplicate fixture IDs")
        metadata["config"] = config
        metadata["fixture_sha256"] = hashlib.sha256(fixture_path.read_bytes()).hexdigest()
        metadata["cases"] = []
        for case in cases:
            fixture = fixture_by_id[case]
            if fixture["phase"] != "normal" or fixture["method"] != "GET" or fixture["status"] != 200 or not fixture["json"]:
                raise ValueError(f"invalid fixture: {case}")
            metadata["cases"].append({key: fixture[key] for key in ("id", "method", "path", "status")})
        metadata["environment"] = environment_info()
        metadata["compose_project"] = args.project
        metadata["dockerfile_from"] = {
            "api": from_references(api / "docker/xiv-craftsmanship-api/Dockerfile"),
            "db": from_references(db / "docker/develop/xiv-craftsmanship-db/Dockerfile"),
        }
        compose_config = json.loads(capture(compose + ["config", "--format", "json"], env))
        k6_reference = compose_config["services"]["k6"]["image"]
        if not re.fullmatch(r"grafana/k6:[0-9]+\.[0-9]+\.[0-9]+", k6_reference):
            raise ValueError("expected a numeric k6 tag from the shared Compose file")
        metadata["k6_reference"] = k6_reference
        ensure_unused(args.project)
        owns_project = True
        write_metadata(metadata_path, metadata)

        logged(compose + ["pull", "k6"], diagnostics / "pull.log", env)
        k6_image = image_info(k6_reference)
        if not k6_image["repo_digests"] or not any(
            re.search(r"@sha256:[0-9a-f]{64}$", digest) for digest in k6_image["repo_digests"]
        ):
            raise ValueError("k6 image digest unavailable")
        metadata["images"] = {"k6": k6_image}
        logged(compose + ["--progress", "plain", "build", "db", "api"], diagnostics / "build.log", env)
        # BuildKit prints resolved FROM digests when available; keep the build log
        # separately from the metadata. Dockerfile tags themselves are not immutable.
        metadata["build_log_base_references"] = sorted(set(re.findall(
            r"(?m)\bFROM\s+([^\s]+@sha256:[0-9a-f]{64})(?=\s|$)",
            (diagnostics / "build.log").read_text(encoding="utf-8", errors="replace"))))
        logged(compose + ["up", "-d", "--no-build", "--wait", "--wait-timeout", "480", "db", "api"],
               diagnostics / "startup.log", env)
        for service in ("api", "db"):
            container = capture(compose + ["ps", "-q", service], env)
            if not container or "\n" in container:
                raise ValueError(f"expected exactly one {service} container")
            image = capture(["docker", "inspect", "--format", "{{.Image}}", container])
            metadata["images"][service] = image_info(image)
        # Prevent tag movement/pulling during the run, and write raw files as the caller.
        k6 = compose + ["run", "--rm", "--no-deps", "-T", "--pull", "never",
                        "--user", f"{os.getuid()}:{os.getgid()}"]
        metadata["k6_version"] = capture(k6 + ["k6", "version"], env)
        if not re.search(r"\bv?" + re.escape(k6_reference.split(":")[-1]) + r"\b",
                         metadata["k6_version"]):
            raise ValueError("running k6 version differs from pinned tag")
        write_metadata(metadata_path, metadata)

        for case in cases:
            if image_info(k6_reference)["id"] != k6_image["id"]:
                raise ValueError("k6 image changed during measurement")
            print(f"Measuring {case}", flush=True)
            logged(k6 + ["--volume", f"{HERE}:/performance:ro",
                         "--volume", f"{raw}:/results",
                         "-e", f"PERF_CASE={case}", "k6", "run",
                         "--out", f"json=/results/{case}.json.gz", "/performance/measure.js"],
                   diagnostics / f"{case}.log", env)
            count = verify_case(raw / f"{case}.json.gz", case, config)
            print(f"{case}: {count} measured HTTP requests verified", flush=True)
            metadata["completed_cases"].append(case)
            write_metadata(metadata_path, metadata)
        if image_info(k6_reference)["id"] != k6_image["id"]:
            raise ValueError("k6 image changed during measurement")

    except (Exception, KeyboardInterrupt) as exc:
        error = str(exc) or type(exc).__name__
    finally:
        if owns_project:
            if error:
                try:
                    logged(compose + ["logs", "--no-color"], diagnostics / "containers.log", env)
                except (Exception, KeyboardInterrupt) as exc:
                    metadata["log_error"] = str(exc)
            try:
                logged(compose + ["down", "--volumes", "--remove-orphans"],
                       diagnostics / "cleanup.log", env)
            except (Exception, KeyboardInterrupt) as exc:
                metadata["cleanup_error"] = str(exc)
                error = error or "Compose cleanup failed"
        metadata["finished_at"] = now()
        metadata["status"] = "failed" if error else "success"
        if error:
            metadata["error"] = error
        write_metadata(metadata_path, metadata)
    if not error:
        try:
            verify_artifact(output)
        except Exception as exc:
            metadata.update(status="failed", error=str(exc))
            write_metadata(metadata_path, metadata)
            error = str(exc)
    if error:
        raise RuntimeError(error)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--api-source", type=Path, required=True)
    parser.add_argument("--fixture-db", type=Path, required=True)
    parser.add_argument("--api-commit", help="expected complete SHA (optional locally)")
    parser.add_argument("--target", choices=("all", "search", "recipe"), default="all")
    parser.add_argument("--project", required=True)
    parser.add_argument("--output", type=Path, required=True)
    signal.signal(signal.SIGTERM, stop)
    try:
        run(parser.parse_args())
    except (Exception, KeyboardInterrupt) as exc:
        print(f"API performance measurement failed: {exc}", file=sys.stderr)
        sys.exit(1)
