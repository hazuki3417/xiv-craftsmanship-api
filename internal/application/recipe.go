package application

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
)

func (u *Service) GetRecipe(ctx context.Context, id string) (*Recipe, error) {
	craft, err := u.repository.GetCraftByID(ctx, id)
	if errors.Is(err, ErrNotFound) { return nil, ErrNotFound }
	if err != nil { return nil, err }
	if craft == nil || craft.ID != id { return nil, ErrInconsistent }
	builder := recipeBuilder{repository: u.repository, active: map[string]bool{}, memo: map[string]cachedRecipe{}, candidates: map[string][]*domain.Craft{}}
	result, err := builder.build(ctx, craft, 0)
	if err != nil { return nil, err }
	return &result.value, nil
}

// The response includes all candidate recipes, not just a selected path.
// Cache completed subtrees and reject cycles before memoization.
type recipeBuilder struct {
	repository Repository
	active map[string]bool
	memo map[string]cachedRecipe
	candidates map[string][]*domain.Craft
}

// Bound the expanded JSON tree, including repeated cached branches.
const maxRecipeDepth = 50
const maxExpandedNodes = 10000

type cachedRecipe struct {
	value Recipe
	nodes int
	height int
}

func (b *recipeBuilder) build(ctx context.Context, c *domain.Craft, depth int) (cachedRecipe, error) {
	if err := ctx.Err(); err != nil { return cachedRecipe{}, err }
	if !domain.ValidCraft(c) || depth > maxRecipeDepth || b.active[c.ID] { return cachedRecipe{}, ErrInconsistent }
	if cached, ok := b.memo[c.ID]; ok {
		if depth + cached.height > maxRecipeDepth { return cachedRecipe{}, ErrInconsistent }
		return cached, nil
	}
	b.active[c.ID] = true
	defer delete(b.active, c.ID)
	result := cachedRecipe{value: Recipe{RecipeID: c.ID, ItemID: c.ItemID, ItemName: c.Name, Job: c.Job, CraftLevel: *c.RecipeLevel, Pieces: c.Pieces, Materials: []Material{}}, nodes: 1}
	materials, err := b.repository.GetRecipeMaterials(ctx, c.ID)
	if err != nil { return cachedRecipe{}, err }
	for _, m := range materials {
		if !domain.ValidMaterial(c, m) {
			return cachedRecipe{}, ErrInconsistent
		}
		result.nodes++
		if result.nodes > maxExpandedNodes { return cachedRecipe{}, fmt.Errorf("%w: expanded tree too large", ErrInconsistent) }
		material := Material{ItemID: m.ChildItemID, ItemName: m.ChildItemName, Quantity: m.Quantity, Type: m.Type, IsCraftable: m.IsCraftable, IsCrystal: m.IsCrystal, Recipes: []Recipe{}}
		candidates, ok := b.candidates[m.ChildItemID]
		if !ok {
			candidates, err = b.repository.GetCraftsByItemID(ctx, m.ChildItemID)
			if err != nil { return cachedRecipe{}, err }
			for _, candidate := range candidates {
				if candidate == nil || candidate.ItemID != m.ChildItemID { return cachedRecipe{}, ErrInconsistent }
			}
			sort.Slice(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
			b.candidates[m.ChildItemID] = candidates
		}
		if m.IsCraftable != (len(candidates) > 0) { return cachedRecipe{}, fmt.Errorf("%w: classification and candidates disagree", ErrInconsistent) }
		for i, candidate := range candidates {
			if i > 0 && candidates[i-1].ID == candidate.ID { return cachedRecipe{}, ErrInconsistent }
			child, err := b.build(ctx, candidate, depth+1)
			if err != nil { return cachedRecipe{}, err }
			result.nodes += child.nodes
			if result.nodes > maxExpandedNodes { return cachedRecipe{}, fmt.Errorf("%w: expanded tree too large", ErrInconsistent) }
			result.height = max(result.height, child.height+1)
			material.Recipes = append(material.Recipes, child.value)
		}
		result.value.Materials = append(result.value.Materials, material)
	}
	// Order siblings before caching so every candidate subtree uses the same order.
	sort.SliceStable(result.value.Materials, func(i, j int) bool {
		a, b := result.value.Materials[i], result.value.Materials[j]
		if a.IsCrystal != b.IsCrystal {
			return a.IsCrystal
		}
		if a.IsCraftable != b.IsCraftable {
			return a.IsCraftable
		}
		if a.ItemName != b.ItemName {
			return a.ItemName < b.ItemName
		}
		return a.ItemID < b.ItemID
	})
	b.memo[c.ID] = result
	return result, nil
}
