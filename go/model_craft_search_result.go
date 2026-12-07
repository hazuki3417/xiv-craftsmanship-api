package openapi

type CraftSearchResult struct {
	Items []Craft `json:"items"`
	HasMore bool `json:"hasMore"`
}
