package usecase

import (
	"fmt"
	"sort"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/payload"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/service"
	"go.uber.org/zap"
)

type UseCase struct {
	logger     *zap.Logger
	service    *service.Service
	repository *repository.Repository
}

func New(logger *zap.Logger, service *service.Service, repository *repository.Repository) *UseCase {
	return &UseCase{
		logger:     logger,
		service:    service,
		repository: repository,
	}
}

func (u *UseCase) GetCrafts(name string) ([]*payload.Craft, error) {
	crafts, err := u.repository.GetCrafts(name)
	if err != nil {
		return nil, err
	}

	var result []*payload.Craft
	for _, craft := range crafts {
		result = append(result, &payload.Craft{
			RecipeId:   craft.Id,
			ItemId:     craft.ItemId,
			Name:       craft.Name,
			Job:        craft.Job,
			Pieces:     craft.Pieces,
			ItemLevel:  craft.ItemLevel,
			CraftLevel: craft.RecipeLevel,
		})
	}

	return result, nil
}

// GetRecipe assembles a complete recipe graph from the requested recipe ID.
// Material classification is authoritative DB data. Inconsistencies block the
// entire response rather than silently treating a craftable item as a leaf.
func (u *UseCase) GetRecipe(recipeId string) (*payload.Recipe, error) {
	root, err := u.repository.GetCraftByRecipeId(recipeId)
	if err != nil {
		return nil, err
	}

	itemMap := make(map[string]map[string][]payload.Material)
	discovered := make(map[string]bool)
	frontier := []string{root.ItemId}
	for len(frontier) > 0 {
		var batch []string
		for _, id := range frontier {
			if !discovered[id] {
				discovered[id] = true
				batch = append(batch, id)
			}
		}
		if len(batch) == 0 {
			break
		}
		// Avoid constructing a runaway graph from corrupt cyclic DB data.
		if len(discovered) > 10000 {
			return nil, fmt.Errorf("recipe graph exceeds item limit")
		}
		rows, err := u.repository.GetMaterials(batch)
		if err != nil {
			return nil, err
		}
		frontier = nil
		for _, row := range rows {
			material := payload.Material{
				ItemId:      row.ChildItemId,
				ItemName:    row.ChildItemName,
				Quantity:    row.Quantity,
				Type:        row.Type,
				IsCraftable: row.IsCraftable,
				IsCrystal:   row.IsCrystal,
				Recipes:     []payload.Recipe{},
			}
			if err := checkMaterialAttributes(material); err != nil {
				return nil, err
			}
			if itemMap[row.ParentItemId] == nil {
				itemMap[row.ParentItemId] = make(map[string][]payload.Material)
			}
			itemMap[row.ParentItemId][row.RecipeId] =
				append(itemMap[row.ParentItemId][row.RecipeId], material)
			if row.IsCraftable && !discovered[row.ChildItemId] {
				frontier = append(frontier, row.ChildItemId)
			}
		}
	}

	ids := make([]string, 0, len(discovered))
	for id := range discovered {
		ids = append(ids, id)
	}
	crafts, err := u.repository.GetCraftsByItemIds(ids)
	if err != nil {
		return nil, err
	}
	byRecipe := make(map[string]payload.Craft, len(crafts))
	byItem := make(map[string][]string)
	for _, craft := range crafts {
		byRecipe[craft.Id] = payload.Craft{
			RecipeId: craft.Id,
			ItemId:   craft.ItemId,
			Name:     craft.Name,
			Job:      craft.Job,
			Pieces:   craft.Pieces,
		}
		byItem[craft.ItemId] = append(byItem[craft.ItemId], craft.Id)
	}
	for id := range byItem {
		sort.Strings(byItem[id])
	}
	// If the materialized crafts view is out of sync, fail rather than
	// claiming that the requested recipe has no ingredients.
	if _, ok := byRecipe[root.Id]; !ok {
		return nil, fmt.Errorf("root recipe not available in crafts view: %s", recipeId)
	}

	return buildRecipe(root.Id, itemMap, byRecipe, byItem, make(map[string]bool))
}

// checkMaterialAttributes validates a global classification against the
// usage type returned from the original item_tree relation.
func checkMaterialAttributes(item payload.Material) error {
	if item.Quantity < 1 || item.ItemId == "" || item.ItemName == "" {
		return fmt.Errorf("invalid material data for item %s", item.ItemId)
	}
	if item.IsCraftable && item.IsCrystal {
		return fmt.Errorf("contradictory item classification for %s", item.ItemId)
	}
	if (item.Type == "crystal") != item.IsCrystal ||
		(item.Type != "crystal" && item.Type != "material") {
		return fmt.Errorf("inconsistent material usage for %s", item.ItemId)
	}
	return nil
}

func buildRecipe(
	recipeId string,
	itemMap map[string]map[string][]payload.Material,
	byRecipe map[string]payload.Craft,
	byItem map[string][]string,
	ancestors map[string]bool,
) (*payload.Recipe, error) {
	if ancestors[recipeId] {
		return nil, fmt.Errorf("cyclic crafting recipes at %s", recipeId)
	}
	craft, ok := byRecipe[recipeId]
	if !ok || craft.Pieces < 1 {
		return nil, fmt.Errorf("craft data not found or invalid for recipe %s", recipeId)
	}
	ancestors[recipeId] = true
	defer delete(ancestors, recipeId)

	result := &payload.Recipe{
		RecipeId:  recipeId,
		ItemId:    craft.ItemId,
		Job:       craft.Job,
		Pieces:    craft.Pieces,
		Materials: []payload.Material{},
	}
	for _, ingredient := range itemMap[craft.ItemId][recipeId] {
		if err := checkMaterialAttributes(ingredient); err != nil {
			return nil, err
		}
		ingredient.Recipes = []payload.Recipe{}
		if ingredient.IsCraftable {
			candidates := byItem[ingredient.ItemId]
			if len(candidates) == 0 {
				return nil, fmt.Errorf("craftable item %s has no candidate recipes", ingredient.ItemId)
			}
			for _, candidateId := range candidates {
				candidate, err := buildRecipe(candidateId, itemMap, byRecipe, byItem, ancestors)
				if err != nil {
					return nil, err
				}
				ingredient.Recipes = append(ingredient.Recipes, *candidate)
			}
		} else if len(byItem[ingredient.ItemId]) > 0 {
			return nil, fmt.Errorf("noncraftable item %s has recipes", ingredient.ItemId)
		}
		result.Materials = append(result.Materials, ingredient)
	}
	return result, nil
}
