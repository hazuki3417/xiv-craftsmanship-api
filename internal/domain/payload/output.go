package payload

type Craft struct {
	RecipeId string `json:"recipeId"`
	ItemId string `json:"itemId"`
	Name string `json:"name"`
	Job string `json:"job"`
	Pieces int `json:"pieces"`
	ItemLevel *int `json:"itemLevel"`
	CraftLevel int `json:"craftLevel"`
}

type CraftSearchResult struct {
	Items []Craft `json:"items"`
	HasMore bool `json:"hasMore"`
}

type Recipe struct {
	RecipeId string `json:"recipeId"`
	ItemId string `json:"itemId"`
	ItemName string `json:"itemName"`
	Job string `json:"job"`
	CraftLevel int `json:"craftLevel"`
	Pieces int `json:"pieces"`
	Materials []Material `json:"materials"`
}

type Material struct {
	ItemId string `json:"itemId"`
	ItemName string `json:"itemName"`
	Quantity int `json:"quantity"`
	Type string `json:"type"`
	IsCraftable bool `json:"isCraftable"`
	IsCrystal bool `json:"isCrystal"`
	Recipes []Recipe `json:"recipes"`
}
