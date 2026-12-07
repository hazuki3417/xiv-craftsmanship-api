"""Compare the public Web and API contracts, ignoring generator routing tags."""
import json
from pathlib import Path

api = json.loads(Path("openapi/reference/root.yaml").read_text())
web = json.loads(Path("fixture-web/schemas/openapi.json").read_text())
for path in api["paths"].values():
    for operation in path.values():
        operation.pop("tags", None)
assert api == web, "API contract diverges from the Web contract"
print("OpenAPI contracts match")
