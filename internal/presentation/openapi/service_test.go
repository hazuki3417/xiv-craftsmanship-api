package openapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
)

type craftStub func(context.Context, string) (*application.CraftSearchResult, error)

func (s craftStub) GetCrafts(ctx context.Context, name string) (*application.CraftSearchResult, error) {
	return s(ctx, name)
}

type recipeStub func(context.Context, string) (*application.Recipe, error)

func (s recipeStub) GetRecipe(ctx context.Context, id string) (*application.Recipe, error) {
	return s(ctx, id)
}

func TestHTTPServiceBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, path, argument string
		cause error
		status int
		message string
	}{
		{"missing query", "/craft", "", nil, 400, "invalid request"},
		{"malformed query", "/craft?name=%ZZ", "", nil, 400, "invalid request"},
		{"empty query", "/craft?name=", "", application.ErrInvalidSearch, 400, "name is required"},
		{"search success", "/craft?name=A", "A", nil, 200, ""},
		{"search unavailable", "/craft?name=A", "A", fmt.Errorf("wrapped: %w", application.ErrUnavailable), 503, "database unavailable"},
		{"search internal", "/craft?name=A", "A", errors.New("internal detail"), 500, "unable to retrieve complete data"},
		{"recipe success", "/recipe/recipe00001", "recipe00001", nil, 200, ""},
		{"recipe missing", "/recipe/unknown", "unknown", application.ErrNotFound, 404, "recipe not found"},
		{"recipe canceled", "/recipe/unknown", "unknown", context.Canceled, 503, "database unavailable"},
		{"recipe inconsistent", "/recipe/unknown", "unknown", application.ErrInconsistent, 500, "unable to retrieve complete data"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			check := func(arg string) { calls++; if arg != tc.argument { t.Fatalf("argument: %q", arg) } }
			craft := craftStub(func(_ context.Context, name string) (*application.CraftSearchResult, error) {
				check(name)
				return &application.CraftSearchResult{Items: []application.Craft{}}, tc.cause
			})
			recipe := recipeStub(func(_ context.Context, id string) (*application.Recipe, error) {
				check(id)
				return &application.Recipe{RecipeID: id, Materials: []application.Material{}}, tc.cause
			})
			router := NewRouter(NewCraftAPIController(NewCraftAPIService(craft), WithCraftAPIErrorHandler(ContractErrorHandler)), NewRecipeAPIController(NewRecipeAPIService(recipe), WithRecipeAPIErrorHandler(ContractErrorHandler)))
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if res.Code != tc.status || res.Header().Get("Content-Type") != "application/json; charset=UTF-8" { t.Fatalf("status/header: %d %v", res.Code, res.Header()) }
			expectedCalls := 1
			if tc.name == "missing query" || tc.name == "malformed query" { expectedCalls = 0 }
			if calls != expectedCalls { t.Fatalf("calls: %d", calls) }
			if tc.message != "" {
				var body ApiError
				if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.Error != tc.message { t.Fatalf("body: %s", res.Body.String()) }
			} else {
				var body map[string]json.RawMessage
				if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil { t.Fatal(err) }
				key := "items"
				if tc.name == "recipe success" { key = "materials" }
				if string(body[key]) != "[]" { t.Fatalf("body: %s", res.Body.String()) }
			}
		})
	}
}
