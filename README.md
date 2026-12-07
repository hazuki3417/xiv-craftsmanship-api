# XIV Craftsmanship API

REST contract v2 follows xiv-craftsmanship-web schemas/openapi.json. Company crafting is an extension and excluded by job from search and recipe lookup. Existing database IDs remain unchanged.

Search trims surrounding whitespace, treats SQL wildcard characters literally, ranks exact/prefix/other matches, and returns the first 50 of up to 51 rows. C collation is case-sensitive and deterministic; the name sort is Unicode byte order (not Japanese dictionary order). Job order follows the eight crafting jobs (both 革細工師 and historical 皮細工師 share position). Recipe candidates are sorted by recipe ID. Recipe expansion follows recipe-specific edges; no materials is a valid recipe. Missing candidates, invalid attributes and cycles are errors, not leaf fallback.

Requires the classification schema and finalized data from xiv-craftsmanship-db PR #3. Run go test ./... for unit tests; TEST_DATABASE=1 go test ./... enables repository integration tests against initialized PostgreSQL. Service deployment is a separate phase. Published-image integration has been verified for representative Web/API/DB user flows (Web PR #46, 2026-12-07).

The OpenAPI JSON document is stored in root.yaml (JSON is valid YAML). Tags preserve the existing Go controller grouping. Existing controllers are retained. Transport models are generated, and services map validated domain payloads to those models. Cross-repository contract checks run in Dataset Integration.

Recipe expansion rejects conflicting candidate flags, duplicate candidate IDs, depth above 50 and expanded trees exceeding 10,000 recipe/material nodes (including repeated cached branches). These limits are defensive; validate boundary behavior with synthetic fixtures and representative real recipes. Investigate actual failures before changing limits.

## Dataset integration

CI / Dataset Integration checks out fixed DB and Web revisions, builds the DB from the checked-in seed, compares OpenAPI documents, and exercises search and recursive recipe responses through HTTP handlers. The test is a representative sample, not a full-catalog audit. It does not deploy or change the existing deployment workflow.

## Data authority and verification policy

The scraping source is authoritative for game data. Do not manually rewrite source values merely to make tests pass. Verify our own extraction, transformation, relational constraints, derived attributes and API contract; do not attempt to certify every source recipe. Routine integration tests use representative real recipes and unit tests cover normal, exceptional and boundary behavior. No full-catalog recursive audit is required, including manual execution.

When an issue arises, reproduce the specific recipe and compare source information, scraped records, DB import/finalization, API output and Web consumption. Fix the actual cause in the responsible layer. If the authoritative source itself is inconsistent, record the evidence and handle the affected request explicitly rather than inventing corrected data or silently returning an incomplete BOM.

## OpenAPI model generation

Generator version is fixed to 7.12.0. `make inspect` validates the specification; `make gen-preview` generates models twice in isolated temporary directories, compares the results and prints them; `make gen` replaces only go/model_*.go after successful generation; `make gen-check` compares committed models with fresh output. Handwritten services, controllers and domain code are not overwritten. CI regenerates twice, compares committed models with fresh output, and tests the handwritten service mapping. Generated required-field helpers are not used for outgoing JSON: the domain validates semantics, including false booleans and empty arrays.

## Branch strategy

- `develop` is the default and development integration branch. Create working branches from it and target normal pull requests at `develop`.
- `main` is the release branch. Release through a `develop` → `main` pull request, rather than direct development commits.
- Merge only after applicable CI checks succeed and explicit approval is given.
- Delete merged working branches as routine maintenance.
- Existing ECR publication is restricted to `main`.

## GHCR image publication

Pushes to main and manual dispatches from develop/main publish to GHCR after API Validation, Dataset Integration and OpenAPI Generation succeed. Pull requests build without pushing. Images carry a commit SHA tag and a develop (last published development image) or latest (main) alias. A rerun may replace a SHA tag. The three-layer application integration suite uses image tags directly (develop by default; a SHA tag can be selected when needed). The Smoke Test records actual image IDs and RepoDigests rather than resolving digests in advance. Package visibility and read access are managed in GHCR. Existing ECR publication and production deployment are unchanged.

## Three-layer application integration

See [Web integration testing](https://github.com/hazuki3417/xiv-craftsmanship-web/blob/develop/docs/integration-testing.md) for Smoke and browser E2E. Develop image publication is manual; the existing main publication rules remain unchanged. E2E is manual or triggered by E2E-related changes in Web PRs targeting develop and pushes to develop. Image publication does not trigger E2E, and cross-repository workflow chaining is out of scope. Dataset Integration remains an independent API CI that checks fixed DB/Web revisions.
