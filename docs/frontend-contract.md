# Frontend Recipe / DB contract

Coordinated branch: `feat/align-frontend-recipe-contract` in
`xiv-craftsmanship-db` and `xiv-craftsmanship-api`.

- `GET /recipe/{recipeId}` returns a complete recipe with recursively nested
  `materials[]`, every material including nonnullable `isCraftable` and
  `isCrystal` booleans as specified in the OpenAPI definition.
- Classification is read from `items.is_craftable` and `items.is_crystal`
  computed after the **complete** DB data import. Never infer classification
  from the response candidates, nor substitute a leaf for missing data.
- Every craftable material must include all its candidate recipes, even if the
  same item also has multiple recipes. Candidate ordering is by recipe ID.
  Cycles or inconsistent data result in an error, not a partial BOM.
- Unknown recipe IDs return HTTP 404. Database and contract failures are not 404.
  Empty-material recipes return a complete root with `materials: []`.
- Existing `GET /craft?name=...` supports product-name matching; the current
  frontend has not yet integrated this search UI.
- The frontend can consume the recipe JSON through its own server proxy, but
  needs the DB migration/deployment first. Its generated OpenAPI client still
  reflects the old schema and must be regenerated when wired into the UI.

## Deployment order

1. Deploy or migrate `xiv-craftsmanship-db`, import complete recipes/item_tree,
   run classification finalization, refresh `crafts`.
2. Deploy the updated API against the validated DB schema.
3. Configure the frontend server-side `API_URL` and verify its strict recipe
   validator with a real recipe. No automatic fallback to demo data.

Old API against new DB is safe for reads; new API against old DB fails because
the required columns are absent. No production migration has been executed.
