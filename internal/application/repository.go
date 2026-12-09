package application

import (
	"context"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
)

type Repository interface {
	GetCrafts(context.Context, string) ([]*domain.Craft, error)
	GetCraftByID(context.Context, string) (*domain.Craft, error)
	GetCraftsByItemID(context.Context, string) ([]*domain.Craft, error)
	GetRecipeMaterials(context.Context, string) ([]*domain.Material, error)
}
