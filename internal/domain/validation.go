package domain

import (
	"regexp"
	"strings"
)

var idPattern = regexp.MustCompile("^[0-9a-z]{11}$")

// ValidCraft reports whether a retrieved craft satisfies the existing data rules.
func ValidCraft(c *Craft) bool {
	return c != nil && idPattern.MatchString(c.ID) && idPattern.MatchString(c.ItemID) &&
		strings.TrimSpace(c.Name) != "" && strings.TrimSpace(c.Job) != "" &&
		c.RecipeLevel != nil && *c.RecipeLevel > 0 && c.Pieces >= 1 && c.Pieces <= 999 &&
		(c.ItemLevel == nil || *c.ItemLevel > 0)
}

// ValidMaterial checks identity, quantity and classification against its craft.
func ValidMaterial(c *Craft, m *Material) bool {
	return c != nil && m != nil && m.RecipeID == c.ID && m.ParentItemID == c.ItemID &&
		idPattern.MatchString(m.ChildItemID) && strings.TrimSpace(m.ChildItemName) != "" &&
		m.Quantity >= 1 && m.Quantity <= 999 &&
		(m.Type == "material" || m.Type == "crystal") &&
		(m.Type == "crystal") == m.IsCrystal && !(m.IsCrystal && m.IsCraftable)
}
