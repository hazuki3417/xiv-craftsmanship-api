package openapi

import "github.com/hazuki3417/xiv-craftsmanship-api/internal/application"

// Domain validation occurs before mapping to the generated transport models.
// Allocate arrays even when empty, and preserve nullable itemLevel.
func mapCraftSearch(source *application.CraftSearchResult) CraftSearchResult {
	result := CraftSearchResult{Items: make([]Craft, 0, len(source.Items)), HasMore: source.HasMore}
	for _, c := range source.Items {
		var level *int32
		if c.ItemLevel != nil {
			value := int32(*c.ItemLevel)
			level = &value
		}
		result.Items = append(result.Items, Craft{RecipeId: c.RecipeID, ItemId: c.ItemID, Name: c.Name, Job: c.Job, CraftLevel: int32(c.CraftLevel), Pieces: int32(c.Pieces), ItemLevel: level})
	}
	return result
}

func mapRecipe(source application.Recipe) Recipe {
	result := Recipe{RecipeId: source.RecipeID, ItemId: source.ItemID, ItemName: source.ItemName, Job: source.Job, CraftLevel: int32(source.CraftLevel), Pieces: int32(source.Pieces), Materials: make([]Material, 0, len(source.Materials))}
	for _, m := range source.Materials {
		material := Material{ItemId: m.ItemID, ItemName: m.ItemName, Quantity: int32(m.Quantity), Type: ItemType(m.Type), IsCraftable: m.IsCraftable, IsCrystal: m.IsCrystal, Recipes: make([]Recipe, 0, len(m.Recipes))}
		for _, child := range m.Recipes {
			material.Recipes = append(material.Recipes, mapRecipe(child))
		}
		result.Materials = append(result.Materials, material)
	}
	return result
}
