package application

import (
	"context"
	"strings"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
)

func (u *Service) GetCrafts(ctx context.Context, name string) (*CraftSearchResult, error) {
	name = strings.TrimSpace(name)
	if name == "" { return nil, ErrInvalidSearch }
	crafts, err := u.repository.GetCrafts(ctx, name)
	if err != nil { return nil, err }
	result := &CraftSearchResult{Items: []Craft{}, HasMore: len(crafts) > 50}
	for i, c := range crafts {
		if i == 50 { break }
		if !domain.ValidCraft(c) { return nil, ErrInconsistent }
		result.Items = append(result.Items, Craft{RecipeID: c.ID, ItemID: c.ItemID, Name: c.Name, Job: c.Job, Pieces: c.Pieces, ItemLevel: c.ItemLevel, CraftLevel: *c.RecipeLevel})
	}
	return result, nil
}

