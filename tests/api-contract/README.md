# API contract baseline capture

Refs #14. This is a capture-only stage, not the k6 regression test.
The API and database checkouts must be clean and match baseline.json.

From the repository root, with Docker Compose v2 and Python 3:
```sh
BASELINE_API=/absolute/path/to/baseline-api \
FIXTURE_DB=/absolute/path/to/fixture-db \
CAPTURE_DIR=/absolute/path/to/new-capture-directory \
COMPOSE_PROJECT_NAME=api-contract-capture-local \
bash tests/api-contract/capture.sh
```

Use an isolated Compose project name. The capture stops its own DB after the normal cases and removes its containers and volumes on exit. Do not point this at a shared Compose project.
The Actions workflow uploads raw bodies, HTTP metadata, case definitions, baseline SHAs and logs, including on failure.
Cases without a specified status are observations only and require review before becoming regression assertions.
Check the OpenAPI contract, static SQL findings, error details, ordering and recursive structures before approving fixtures. Do not regenerate fixtures during regular CI.
No k6 version or fixture is fixed yet; the final regression workflow must build the API under test, not the baseline checkout.
