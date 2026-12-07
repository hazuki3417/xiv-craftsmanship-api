package repository

import (
	"context"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository/schema"
)

type RepositoryInterface interface {
	GetCrafts(context.Context, string) ([]*schema.Craft, error)
	GetCraftByID(context.Context, string) (*schema.Craft, error)
	GetCraftsByItemID(context.Context, string) ([]*schema.Craft, error)
	GetRecipeMaterials(context.Context, string) ([]*schema.Material, error)
}
