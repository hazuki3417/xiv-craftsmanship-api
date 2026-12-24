# API contract regression tests

Refs #14. This is a black-box HTTP/JSON regression suite using the k6 version pinned in [compose.tasks.yaml](../../compose.tasks.yaml).
No Go implementation code or search/tree algorithms are imported into the tests.

## Run locally

Docker Compose v2 and Python 3 are required. Check out the fixed DB revision in a separate directory outside the API checkout. The runner explicitly selects the task file and the `api-test` and `k6` profiles. Use a unique Compose project; the script stops its DB and deletes its volumes on exit.

```sh
API_SOURCE=/absolute/path/to/api-under-test \
FIXTURE_DB=/absolute/path/to/fixture-db \
COMPOSE_PROJECT_NAME=api-contract-local \
bash tests/api-contract/run.sh
```

The API is built from the code under test, not the historical baseline. The DB SHA is checked against baseline.json. k6 is run with 1 VU and 1 iteration per phase: 37 normal cases, then 2 database-unavailable cases. Failed checks or incomplete execution fail CI. JSON object key order is ignored, but keys, types, null, array order and values are compared. Health response is compared as text. HTTP status and Content-Type are checked. No performance thresholds.

## Fixed baseline

API/DB/Web contract revisions: baseline.json. Artifact: https://github.com/hazuki3417/xiv-craftsmanship-api/actions/runs/47998241864/artifacts/16140177779
Original artifact SHA256: 52aebdd016709457b35ef36bc6280f4aa5eccbb6950b9d3e232391a31225a572
The original 39 response records in fixtures/responses.json were extracted from that artifact, not regenerated. baseline.json records the original capture revisions and remains unchanged. Original extracted fixture SHA256: 260e0bae00bcbfce8f090463c5b2aaa3a49dd7ddb9ba6c876d7ecf71f257ccff.

For the material ordering contract change (#38), 31 materials arrays across 8 response records were reordered to crystal, craftable intermediate, terminal material, then itemName and itemId in UTF-8 byte order. All 39 records were compared with the original fixture after applying only that ordering; no other values, types, fields, or array orders were changed. The current reviewed fixture SHA256 is 5886b82e574785aaacf3cc7c63cae270ff1467bfd23a46bb4d5073052dbe6c8b. run.sh verifies the digest against this updated reviewed fixture. cases.json records all 43 acquisition inputs, including 4 observations outside the fixed suite.

Observation-only cases: unknown path 404, unsupported method 405, trailing slash 301, /openapi.yaml 404. These are outside the selected API contract and are not regression assertions.
The fixed dataset cannot reproduce empty recipe materials, cycles, inconsistent classification or defensive limits; existing internal tests remain responsible. No synthetic data or Web process is used.

During the internal optimization (#12), this suite, fixtures, DB revision, public OpenAPI contract and execution/CI configuration must not be changed, skipped or relaxed. Baseline capture tooling has been removed. The captured artifact and Git history document the source. Changes to the contract require a separate explicit decision.
