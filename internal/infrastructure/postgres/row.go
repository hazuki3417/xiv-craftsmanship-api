package postgres

type craftRow struct {
	ID string `db:"recipe_id"`
	ItemID string `db:"item_id"`
	Name string `db:"name"`
	Pieces int `db:"pieces"`
	Job string `db:"job"`
	ItemLevel *int `db:"item_level"`
	RecipeLevel *int `db:"recipe_level"`
}

type materialRow struct {
	ID string `db:"id"`
	RecipeID string `db:"recipe_id"`
	ParentItemID string `db:"parent_item_id"`
	ChildItemID string `db:"child_item_id"`
	ChildItemName string `db:"child_item_name"`
	Quantity int `db:"quantity"`
	Type string `db:"type"`
	IsCraftable bool `db:"is_craftable"`
	IsCrystal bool `db:"is_crystal"`
}
