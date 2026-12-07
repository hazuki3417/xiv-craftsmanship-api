# XIV Craftsmanship API

REST contract v2 follows xiv-craftsmanship-web schemas/openapi.json. Company crafting is an extension and excluded by job from search and recipe lookup. Existing database IDs remain unchanged.

Search trims surrounding whitespace, treats SQL wildcard characters literally, ranks exact/prefix/other matches, and returns the first 50 of up to 51 rows. C collation is case-sensitive and deterministic; the name sort is Unicode byte order (not Japanese dictionary order). Job order follows the eight crafting jobs (both 革細工師 and historical 皮細工師 share position). Recipe candidates are sorted by recipe ID. Recipe expansion follows recipe-specific edges; no materials is a valid recipe. Missing candidates, invalid attributes and cycles are errors, not leaf fallback.

Requires the classification schema and finalized data from xiv-craftsmanship-db PR #3. Run go test ./... for unit tests; TEST_DATABASE=1 go test ./... enables repository integration tests against initialized PostgreSQL. Deployment is out of scope.

The OpenAPI JSON document is stored in root.yaml (JSON is valid YAML). Tags preserve the existing Go controller grouping. Existing controllers are retained; model changes are synchronized by hand in this PR, not generator output. Regeneration and cross-repository contract checks remain to be verified.

Recipe expansion rejects conflicting candidate flags, duplicate candidate IDs, depth above 50 and expanded trees exceeding 10,000 recipe/material nodes (including repeated cached branches). These limits are defensive and must be checked against the full dataset in integration tests.

## Dataset integration

CI / Dataset Integration checks out fixed DB and Web revisions, builds the DB from the checked-in seed, compares OpenAPI documents, and exercises search and recursive recipe responses through HTTP handlers. The test is a representative sample, not a full-catalog audit. It does not deploy or change the existing deployment workflow.

The full-catalog audit loads the real PostgreSQL catalog in two bulk queries, then runs the production recipe use case for every supported recipe. It reports failures and the maximum expanded node count and depth. This complements the representative HTTP/SQL integration test; it is not a performance benchmark of every HTTP request.
