package domain

type Craft struct {
	ID string
	ItemID string
	Name string
	Pieces int
	Job string
	ItemLevel *int
	RecipeLevel *int
}

type Material struct {
	ID string
	RecipeID string
	ParentItemID string
	ChildItemID string
	ChildItemName string
	Quantity int
	Type string
	IsCraftable bool
	IsCrystal bool
}
