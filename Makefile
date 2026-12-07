# Explicit target required.
all:
	@echo Please specify the target. >&2
	@exit 1

inspect:
	docker run --rm -v "$(CURDIR)/openapi/reference:/spec:ro" openapitools/openapi-generator-cli:v7.12.0 validate -i /spec/root.yaml

gen:
	bash scripts/generate-models.sh write

gen-preview:
	bash scripts/generate-models.sh preview

gen-check:
	bash scripts/generate-models.sh check
