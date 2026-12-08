package domain_test

import (
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
)

func TestValidCraft(t *testing.T) {
	level := 1
	base := domain.Craft{ID: "recipe00001", ItemID: "item0000001", Name: "素材", Job: "木工師", Pieces: 1, RecipeLevel: &level}
	if !domain.ValidCraft(&base) || domain.ValidCraft(nil) {
		t.Fatal("valid craft or nil handling failed")
	}
	for _, tc := range []struct {
		name string
		change func(*domain.Craft)
	}{
		{"id", func(c *domain.Craft) { c.ID = "invalid" }},
		{"item id", func(c *domain.Craft) { c.ItemID = "invalid" }},
		{"name", func(c *domain.Craft) { c.Name = "　" }},
		{"job", func(c *domain.Craft) { c.Job = " " }},
		{"pieces zero", func(c *domain.Craft) { c.Pieces = 0 }},
		{"pieces overflow", func(c *domain.Craft) { c.Pieces = 1000 }},
		{"recipe level missing", func(c *domain.Craft) { c.RecipeLevel = nil }},
		{"recipe level zero", func(c *domain.Craft) { zero := 0; c.RecipeLevel = &zero }},
		{"item level zero", func(c *domain.Craft) { zero := 0; c.ItemLevel = &zero }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			tc.change(&c)
			if domain.ValidCraft(&c) { t.Fatal("invalid craft accepted") }
		})
	}
	base.Pieces = 999
	if !domain.ValidCraft(&base) { t.Fatal("upper boundary rejected") }
}

func TestValidMaterial(t *testing.T) {
	c := &domain.Craft{ID: "recipe00001", ItemID: "item0000001"}
	base := domain.Material{RecipeID: c.ID, ParentItemID: c.ItemID, ChildItemID: "item0000002", ChildItemName: "素材", Quantity: 1, Type: "material"}
	if !domain.ValidMaterial(c, &base) || domain.ValidMaterial(c, nil) || domain.ValidMaterial(nil, &base) {
		t.Fatal("valid material or nil handling failed")
	}
	for _, tc := range []struct {
		name string
		change func(*domain.Material)
	}{
		{"recipe", func(m *domain.Material) { m.RecipeID = "other" }},
		{"parent", func(m *domain.Material) { m.ParentItemID = "other" }},
		{"child", func(m *domain.Material) { m.ChildItemID = "invalid" }},
		{"name", func(m *domain.Material) { m.ChildItemName = " " }},
		{"quantity zero", func(m *domain.Material) { m.Quantity = 0 }},
		{"quantity overflow", func(m *domain.Material) { m.Quantity = 1000 }},
		{"type", func(m *domain.Material) { m.Type = "other" }},
		{"classification", func(m *domain.Material) { m.IsCrystal = true }},
		{"craftable crystal", func(m *domain.Material) { m.Type = "crystal"; m.IsCrystal = true; m.IsCraftable = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			tc.change(&m)
			if domain.ValidMaterial(c, &m) { t.Fatal("invalid material accepted") }
		})
	}
	base.Quantity = 999
	base.Type = "crystal"
	base.IsCrystal = true
	if !domain.ValidMaterial(c, &base) { t.Fatal("valid crystal rejected") }
}
