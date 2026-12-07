package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/payload"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository/schema"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/service"
	"go.uber.org/zap"
)

var (
	ErrNotFound = errors.New("recipe not found")
	ErrInvalidSearch = errors.New("name is required")
	ErrInconsistent = errors.New("inconsistent recipe data")
	idPattern = regexp.MustCompile("^[0-9a-z]{11}$")
)

type UseCase struct {
	logger *zap.Logger
	service *service.Service
	repository repository.RepositoryInterface
}

func New(logger *zap.Logger, service *service.Service, repository repository.RepositoryInterface) *UseCase {
	return &UseCase{logger: logger, service: service, repository: repository}
}

func validCraft(c *schema.Craft) bool {
	return c != nil && idPattern.MatchString(c.Id) && idPattern.MatchString(c.ItemId) &&
		strings.TrimSpace(c.Name) != "" && strings.TrimSpace(c.Job) != "" &&
		c.RecipeLevel != nil && *c.RecipeLevel > 0 && c.Pieces >= 1 && c.Pieces <= 999 &&
		(c.ItemLevel == nil || *c.ItemLevel > 0)
}

func (u *UseCase) GetCrafts(ctx context.Context, name string) (*payload.CraftSearchResult, error) {
	name = strings.TrimSpace(name)
	if name == "" { return nil, ErrInvalidSearch }
	crafts, err := u.repository.GetCrafts(ctx, name)
	if err != nil { return nil, err }
	result := &payload.CraftSearchResult{Items: []payload.Craft{}, HasMore: len(crafts) > 50}
	for i, c := range crafts {
		if i == 50 { break }
		if !validCraft(c) { return nil, ErrInconsistent }
		result.Items = append(result.Items, payload.Craft{RecipeId: c.Id, ItemId: c.ItemId, Name: c.Name, Job: c.Job, Pieces: c.Pieces, ItemLevel: c.ItemLevel, CraftLevel: *c.RecipeLevel})
	}
	return result, nil
}

func (u *UseCase) GetRecipe(ctx context.Context, id string) (*payload.Recipe, error) {
	craft, err := u.repository.GetCraftByID(ctx, id)
	if errors.Is(err, sql.ErrNoRows) { return nil, ErrNotFound }
	if err != nil { return nil, err }
	if craft == nil || craft.Id != id { return nil, ErrInconsistent }
	builder := recipeBuilder{repository: u.repository, active: map[string]bool{}, memo: map[string]cachedRecipe{}, candidates: map[string][]*schema.Craft{}}
	result, err := builder.build(ctx, craft, 0)
	if err != nil { return nil, err }
	return &result.value, nil
}

// The response includes all candidate recipes, not just a selected path.
// Cache completed subtrees and reject cycles before memoization.
type recipeBuilder struct {
	repository repository.RepositoryInterface
	active map[string]bool
	memo map[string]cachedRecipe
	candidates map[string][]*schema.Craft
}

// Bound the expanded JSON tree, including repeated cached branches.
const maxRecipeDepth = 50
const maxExpandedNodes = 10000

type cachedRecipe struct {
	value payload.Recipe
	nodes int
	height int
}

func (b *recipeBuilder) build(ctx context.Context, c *schema.Craft, depth int) (cachedRecipe, error) {
	if err := ctx.Err(); err != nil { return cachedRecipe{}, err }
	if !validCraft(c) || depth > maxRecipeDepth || b.active[c.Id] { return cachedRecipe{}, ErrInconsistent }
	if cached, ok := b.memo[c.Id]; ok {
		if depth + cached.height > maxRecipeDepth { return cachedRecipe{}, ErrInconsistent }
		return cached, nil
	}
	b.active[c.Id] = true
	defer delete(b.active, c.Id)
	result := cachedRecipe{value: payload.Recipe{RecipeId: c.Id, ItemId: c.ItemId, ItemName: c.Name, Job: c.Job, CraftLevel: *c.RecipeLevel, Pieces: c.Pieces, Materials: []payload.Material{}}, nodes: 1}
	materials, err := b.repository.GetRecipeMaterials(ctx, c.Id)
	if err != nil { return cachedRecipe{}, err }
	for _, m := range materials {
		if m == nil || m.RecipeId != c.Id || m.ParentItemId != c.ItemId || !idPattern.MatchString(m.ChildItemId) ||
			strings.TrimSpace(m.ChildItemName) == "" || m.Quantity < 1 || m.Quantity > 999 ||
			(m.Type != "material" && m.Type != "crystal") || (m.Type == "crystal") != m.IsCrystal || (m.IsCrystal && m.IsCraftable) {
			return cachedRecipe{}, ErrInconsistent
		}
		result.nodes++
		if result.nodes > maxExpandedNodes { return cachedRecipe{}, fmt.Errorf("%w: expanded tree too large", ErrInconsistent) }
		material := payload.Material{ItemId: m.ChildItemId, ItemName: m.ChildItemName, Quantity: m.Quantity, Type: m.Type, IsCraftable: m.IsCraftable, IsCrystal: m.IsCrystal, Recipes: []payload.Recipe{}}
		candidates, ok := b.candidates[m.ChildItemId]
		if !ok {
			candidates, err = b.repository.GetCraftsByItemID(ctx, m.ChildItemId)
			if err != nil { return cachedRecipe{}, err }
			for _, candidate := range candidates {
				if candidate == nil || candidate.ItemId != m.ChildItemId { return cachedRecipe{}, ErrInconsistent }
			}
			sort.Slice(candidates, func(i, j int) bool { return candidates[i].Id < candidates[j].Id })
			b.candidates[m.ChildItemId] = candidates
		}
		if m.IsCraftable != (len(candidates) > 0) { return cachedRecipe{}, fmt.Errorf("%w: classification and candidates disagree", ErrInconsistent) }
		for i, candidate := range candidates {
			if i > 0 && candidates[i-1].Id == candidate.Id { return cachedRecipe{}, ErrInconsistent }
			child, err := b.build(ctx, candidate, depth+1)
			if err != nil { return cachedRecipe{}, err }
			result.nodes += child.nodes
			if result.nodes > maxExpandedNodes { return cachedRecipe{}, fmt.Errorf("%w: expanded tree too large", ErrInconsistent) }
			result.height = max(result.height, child.height+1)
			material.Recipes = append(material.Recipes, child.value)
		}
		result.value.Materials = append(result.value.Materials, material)
	}
	b.memo[c.Id] = result
	return result, nil
}
