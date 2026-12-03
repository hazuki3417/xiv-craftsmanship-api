package repository

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	validator "github.com/go-playground/validator/v10"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository/schema"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
)

type Repository struct {
	logger     *zap.Logger
	validator  *validator.Validate
	postgresql *sqlx.DB
}

func New(logger *zap.Logger, validator *validator.Validate, postgresql *sqlx.DB) *Repository {
	return &Repository{
		logger:     logger,
		validator:  validator,
		postgresql: postgresql,
	}
}

func (r *Repository) GetCrafts(name string) ([]*schema.Craft, error) {
	ctx := context.Background()
	var crafts []*schema.Craft

	query := `
		SELECT recipe_id, item_id, name, pieces, job, item_level, recipe_level
		FROM crafts
		WHERE name ILIKE $1
		ORDER BY name
	`

	err := r.postgresql.SelectContext(ctx, &crafts, query, "%"+name+"%")
	if err != nil {
		return nil, err
	}

	return crafts, nil
}

func (r *Repository) GetCraftsByItemIds(ids []string) ([]*schema.Craft, error) {
	if len(ids) == 0 {
		return []*schema.Craft{}, nil
	}
	ctx := context.Background()
	var crafts []*schema.Craft

	// Prepare placeholders for the IN clause
	placeholders := make([]string, len(ids))
	args := make([]interface{}, len(ids))
	for i, id := range ids {
		placeholders[i] = "$" + strconv.Itoa(i+1)
		args[i] = id
	}

	query := `
		SELECT recipe_id, item_id, name, pieces, job, item_level, recipe_level
		FROM crafts
		WHERE item_id IN (` + strings.Join(placeholders, ", ") + `)
	`

	err := r.postgresql.SelectContext(ctx, &crafts, query, args...)
	if err != nil {
		return nil, err
	}

	return crafts, nil
}

// GetCraftByRecipeId identifies the root recipe even if it has no ingredients.
func (r *Repository) GetCraftByRecipeId(recipeId string) (*schema.Craft, error) {
	var craft schema.Craft
	err := r.postgresql.GetContext(context.Background(), &craft,
		`SELECT recipe_id, item_id, name, pieces, job, item_level, recipe_level
		FROM crafts WHERE recipe_id = $1`, recipeId)
	if err == sql.ErrNoRows {
		return nil, ErrRecipeNotFound
	}
	if err != nil {
		return nil, err
	}
	return &craft, nil
}

func (r *Repository) GetParentItems(recipeId string) ([]*schema.ParentItem, error) {
	ctx := context.Background()
	var materials []*schema.ParentItem

	query := `
		SELECT
			distinct parent_item_id, parent_item_type, parent_item_name
		FROM get_materials($1)
	`

	err := r.postgresql.SelectContext(ctx, &materials, query, recipeId)
	if err != nil {
		return nil, err
	}

	return materials, nil
}

func (r *Repository) GetMaterials(itemIds []string) ([]*schema.Material, error) {
	if len(itemIds) == 0 {
		return []*schema.Material{}, nil
	}
	ctx := context.Background()
	var materials []*schema.Material

	// Prepare placeholders for the IN clause
	placeholders := make([]string, len(itemIds))
	args := make([]interface{}, len(itemIds))
	for i, id := range itemIds {
		placeholders[i] = "$" + strconv.Itoa(i+1)
		args[i] = id
	}

	query := `
		SELECT
			it.id,
			it.recipe_id,
			it.parent_item_id,
			it.child_item_id,
			i.name as child_item_name,
			it.quantity,
			it.type,
			i.is_craftable,
			i.is_crystal
		FROM item_tree it
		JOIN items i
		ON it.child_item_id = i.id
		WHERE it.parent_item_id IN (` + strings.Join(placeholders, ", ") + `)
		ORDER BY it.recipe_id, it.child_item_id, it.id
	`

	err := r.postgresql.SelectContext(ctx, &materials, query, args...)
	if err != nil {
		return nil, err
	}

	return materials, nil
}
