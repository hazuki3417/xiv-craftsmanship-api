package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
	"github.com/jmoiron/sqlx"
)

type Repository struct {
	postgresql *sqlx.DB
}

func New(postgresql *sqlx.DB) *Repository {
	return &Repository{postgresql: postgresql}
}

// Company crafting is retained in the dataset but not exposed by this API version.
const craftColumns = "recipe_id, item_id, name, pieces, job, item_level, recipe_level"

func (r *Repository) GetCrafts(ctx context.Context, name string) ([]*domain.Craft, error) {
	rows := []*craftRow{}
	// strpos is literal: SQL wildcard characters are not interpreted as patterns.
	// C collation provides deterministic, case-sensitive matching and ordering.
	err := r.postgresql.SelectContext(ctx, &rows, `
		SELECT `+craftColumns+` FROM public.crafts
		WHERE job <> 'カンパニー製作' AND strpos(name COLLATE "C", $1) > 0
		ORDER BY CASE WHEN name COLLATE "C" = $1 THEN 0 WHEN strpos(name COLLATE "C", $1) = 1 THEN 1 ELSE 2 END,
			name COLLATE "C", recipe_level,
			CASE job WHEN '木工師' THEN 0 WHEN '鍛冶師' THEN 1 WHEN '甲冑師' THEN 2
			WHEN '彫金師' THEN 3 WHEN '革細工師' THEN 4 WHEN '皮細工師' THEN 4
			WHEN '裁縫師' THEN 5 WHEN '錬金術師' THEN 6 WHEN '調理師' THEN 7 ELSE 8 END,
			recipe_id COLLATE "C"
		LIMIT 51`, name)
	if err != nil { return nil, classifyError(err) }
	crafts := make([]*domain.Craft, 0, len(rows))
	for _, row := range rows { craft := domain.Craft(*row); crafts = append(crafts, &craft) }
	return crafts, nil
}

func (r *Repository) GetCraftByID(ctx context.Context, id string) (*domain.Craft, error) {
	var row craftRow
	err := r.postgresql.GetContext(ctx, &row, "SELECT "+craftColumns+" FROM public.crafts WHERE recipe_id = $1 AND job <> 'カンパニー製作'", id)
	if errors.Is(err, sql.ErrNoRows) { return nil, application.ErrNotFound }
	if err != nil { return nil, classifyError(err) }
	craft := domain.Craft(row)
	return &craft, nil
}

func (r *Repository) GetCraftsByItemID(ctx context.Context, id string) ([]*domain.Craft, error) {
	rows := []*craftRow{}
	err := r.postgresql.SelectContext(ctx, &rows, "SELECT "+craftColumns+" FROM public.crafts WHERE item_id = $1 AND job <> 'カンパニー製作' ORDER BY recipe_id COLLATE \"C\"", id)
	if err != nil { return nil, classifyError(err) }
	crafts := make([]*domain.Craft, 0, len(rows))
	for _, row := range rows { craft := domain.Craft(*row); crafts = append(crafts, &craft) }
	return crafts, nil
}

func (r *Repository) GetRecipeMaterials(ctx context.Context, id string) ([]*domain.Material, error) {
	rows := []*materialRow{}
	err := r.postgresql.SelectContext(ctx, &rows, `
		SELECT t.id, t.recipe_id, t.parent_item_id, t.child_item_id, i.name AS child_item_name,
		       t.quantity, t.type, i.is_craftable, i.is_crystal
		FROM public.item_tree t JOIN public.items i ON i.id = t.child_item_id
		WHERE t.recipe_id = $1 ORDER BY t.child_item_id COLLATE "C", t.id COLLATE "C"`, id)
	if err != nil { return nil, classifyError(err) }
	materials := make([]*domain.Material, 0, len(rows))
	for _, row := range rows { material := domain.Material(*row); materials = append(materials, &material) }
	return materials, nil
}
