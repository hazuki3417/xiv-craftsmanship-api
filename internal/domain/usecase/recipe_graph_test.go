package usecase

import (
	"strings"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/payload"
)

func testCraft(id, itemID string) payload.Craft {
	return payload.Craft{RecipeId: id, ItemId: itemID, Job: "carpenter", Pieces: 2}
}

func TestBuildRecipeNestedCandidates(t *testing.T) {
	crafts := map[string]payload.Craft{
		"root":   testCraft("root", "finished"),
		"part-b": testCraft("part-b", "part"),
		"part-a": testCraft("part-a", "part"),
	}
	materials := map[string]map[string][]payload.Material{
		"finished": {"root": {
			{ItemId: "part", ItemName: "Part", Quantity: 3, Type: "material", IsCraftable: true},
			{ItemId: "fire", ItemName: "Fire Crystal", Quantity: 4, Type: "crystal", IsCrystal: true},
		}},
		"part": {
			"part-a": {{ItemId: "ore", ItemName: "Ore", Quantity: 2, Type: "material"}},
			"part-b": {{ItemId: "wood", ItemName: "Wood", Quantity: 1, Type: "material"}},
		},
	}
	byItem := map[string][]string{"finished": {"root"}, "part": {"part-a", "part-b"}}
	recipe, err := buildRecipe("root", materials, crafts, byItem, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if recipe.Pieces != 2 || len(recipe.Materials) != 2 {
		t.Fatalf("unexpected root recipe: %+v", recipe)
	}
	ingredient := recipe.Materials[0]
	if !ingredient.IsCraftable || ingredient.IsCrystal || len(ingredient.Recipes) != 2 {
		t.Fatalf("incorrect intermediate classification or candidates: %+v", ingredient)
	}
	if ingredient.Recipes[0].RecipeId != "part-a" || ingredient.Recipes[1].RecipeId != "part-b" {
		t.Fatal("candidate order must be deterministic")
	}
	if recipe.Materials[1].IsCraftable || !recipe.Materials[1].IsCrystal || len(recipe.Materials[1].Recipes) != 0 {
		t.Fatal("crystals must not receive recipe candidates")
	}
}

func TestBuildRecipeEmptyRoot(t *testing.T) {
	craft := testCraft("root", "finished")
	result, err := buildRecipe("root", nil, map[string]payload.Craft{"root": craft}, nil, map[string]bool{})
	if err != nil || result == nil || result.Materials == nil || len(result.Materials) != 0 {
		t.Fatalf("valid empty-material recipe failed: result=%+v err=%v", result, err)
	}
}

func TestBuildRecipeRejectsInvalidCandidatesAndCycles(t *testing.T) {
	crafts := map[string]payload.Craft{
		"root": testCraft("root", "finished"),
		"loop": testCraft("loop", "part"),
	}
	materials := map[string]map[string][]payload.Material{
		"finished": {"root": {{ItemId: "part", ItemName: "Part", Quantity: 1, Type: "material", IsCraftable: true}}},
		"part":     {"loop": {{ItemId: "finished", ItemName: "Finished", Quantity: 1, Type: "material", IsCraftable: true}}},
	}
	byItem := map[string][]string{"part": {"loop"}, "finished": {"root"}}
	_, err := buildRecipe("root", materials, crafts, byItem, map[string]bool{})
	if err == nil || !strings.Contains(err.Error(), "cyclic") {
		t.Fatalf("expected cycle error, got %v", err)
	}

	_, err = buildRecipe("root", materials, crafts, map[string][]string{}, map[string]bool{})
	if err == nil || !strings.Contains(err.Error(), "no candidate") {
		t.Fatalf("expected missing candidates error, got %v", err)
	}
}

func TestMaterialAttributesRejectContradictions(t *testing.T) {
	valid := []payload.Material{
		{ItemId: "leaf", ItemName: "Leaf", Quantity: 1, Type: "material"},
		{ItemId: "part", ItemName: "Part", Quantity: 1, Type: "material", IsCraftable: true},
		{ItemId: "crystal", ItemName: "Crystal", Quantity: 1, Type: "crystal", IsCrystal: true},
	}
	for _, item := range valid {
		if err := checkMaterialAttributes(item); err != nil {
			t.Errorf("valid material rejected: %+v, err=%v", item, err)
		}
	}
	invalid := []payload.Material{
		{ItemId: "wrong", ItemName: "Wrong", Quantity: 1, Type: "crystal"},
		{ItemId: "both", ItemName: "Both", Quantity: 1, Type: "crystal", IsCrystal: true, IsCraftable: true},
		{ItemId: "bad", ItemName: "Bad", Quantity: 1, Type: "other"},
	}
	for _, item := range invalid {
		if err := checkMaterialAttributes(item); err == nil {
			t.Errorf("invalid classification accepted: %+v", item)
		}
	}
}
