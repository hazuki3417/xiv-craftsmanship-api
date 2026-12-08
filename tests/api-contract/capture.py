"""Capture raw HTTP responses for review; never update committed fixtures."""
import http.client
import json
import sys
from pathlib import Path
from urllib.parse import urlsplit

base, directory, phase = sys.argv[1:]
target = urlsplit(base)
out = Path(directory)
cases = json.loads(Path(__file__).with_name("cases.json").read_text())
failed = False
for case in cases:
    if case.get("phase", "normal") != phase:
        continue
    cid = case["id"]
    conn = http.client.HTTPConnection(target.hostname, target.port, timeout=90)
    errors = []
    try:
        conn.request(case.get("method", "GET"), case["path"])
        res = conn.getresponse()
        raw = res.read()
        (out / f"{cid}.body").write_bytes(raw)
        meta = {"case": case, "status": res.status,
                "contentType": res.getheader("Content-Type"),
                "location": res.getheader("Location")}
        if "status" in case and res.status != case["status"]:
            errors.append("unexpected status")
        if "text" in case and raw.decode().strip() != case["text"]:
            errors.append("unexpected text")
        if case.get("json"):
            if not (meta["contentType"] or "").lower().startswith("application/json"):
                errors.append("unexpected content type")
            try:
                body = json.loads(raw)
                if "count" in case and (not isinstance(body.get("items"), list)
                    or len(body["items"]) != case["count"]
                    or body.get("hasMore") is not case["hasMore"]):
                    errors.append("unexpected count or hasMore")
            except (ValueError, AttributeError, TypeError) as exc:
                errors.append(f"invalid JSON: {exc}")
        if cid == "R08" and raw != (out / "R03-astro.body").read_bytes():
            if json.loads(raw) != json.loads((out / "R03-astro.body").read_bytes()):
                errors.append("repeat response differs")
    except Exception as exc:
        meta = {"case": case}
        errors.append(str(exc))
    finally:
        conn.close()
    meta["errors"] = errors
    (out / f"{cid}.json").write_text(json.dumps(meta, ensure_ascii=False, indent=2) + "\n")
    print(cid, meta.get("status"), errors, flush=True)
    failed |= bool(errors)
sys.exit(int(failed))
