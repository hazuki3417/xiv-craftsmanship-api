package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
)

type fixture struct {
	rows []*domain.Craft
	byID map[string]*domain.Craft
	byItem map[string][]*domain.Craft
	materials map[string][]*domain.Material
}
func (f fixture) GetCrafts(context.Context, string) ([]*domain.Craft,error) { return f.rows,nil }
func (f fixture) GetCraftByID(_ context.Context,id string) (*domain.Craft,error) {
	if c:=f.byID[id]; c!=nil {return c,nil}; return nil,application.ErrNotFound
}
func (f fixture) GetCraftsByItemID(_ context.Context,id string) ([]*domain.Craft,error) {return f.byItem[id],nil}
func (f fixture) GetRecipeMaterials(_ context.Context,id string) ([]*domain.Material,error) {return f.materials[id],nil}
func craft(id,item string) *domain.Craft { level:=1;return &domain.Craft{ID:id,ItemID:item,Name:"素材",Job:"木工師",Pieces:1,RecipeLevel:&level} }

func TestSearch(t *testing.T) {
	ctx:=context.Background()
	for _,n:=range []int{0,50,51} {
		f:=fixture{}
		for i:=0;i<n;i++ {f.rows=append(f.rows,craft("recipe00001","item0000001"))}
		u:=application.New(f)
		result,err:=u.GetCrafts(ctx," 素材 ")
		if err!=nil {t.Fatal(err)}
		if result.Items==nil || len(result.Items)!=min(n,50) || result.HasMore!=(n>50) {t.Fatalf("unexpected search result %+v",result)}
		if _,err=u.GetCrafts(ctx," ");!errors.Is(err,application.ErrInvalidSearch){t.Fatalf("expected invalid input, got %v",err)}
	}
}

func TestRecipe(t *testing.T) {
	ctx:=context.Background()
	root:=craft("recipe00001","item0000001")
	child:=craft("recipe00002","item0000002")
	m:=&domain.Material{RecipeID:root.ID,ParentItemID:root.ItemID,ChildItemID:child.ItemID,ChildItemName:child.Name,Quantity:2,Type:"material",IsCraftable:true}
	f:=fixture{byID:map[string]*domain.Craft{root.ID:root,child.ID:child},byItem:map[string][]*domain.Craft{child.ItemID:{child},root.ItemID:{root}},materials:map[string][]*domain.Material{root.ID:{m}}}
	u:=application.New(f)
	result,err:=u.GetRecipe(ctx,root.ID)
	if err!=nil {t.Fatal(err)}
	if len(result.Materials)!=1 || len(result.Materials[0].Recipes)!=1 || result.Materials[0].Recipes[0].Materials==nil || result.ItemName!=root.Name || result.CraftLevel!=1 {t.Fatalf("unexpected tree %+v",result)}
	if _,err=u.GetRecipe(ctx,"missing");!errors.Is(err,application.ErrNotFound){t.Fatalf("expected not found, got %v",err)}
	delete(f.byItem,child.ItemID)
	if _,err=u.GetRecipe(ctx,root.ID);!errors.Is(err,application.ErrInconsistent){t.Fatalf("expected missing candidate error, got %v",err)}
	f.byItem[child.ItemID]=[]*domain.Craft{child}
	f.materials[child.ID]=[]*domain.Material{{RecipeID:child.ID,ParentItemID:child.ItemID,ChildItemID:root.ItemID,ChildItemName:root.Name,Quantity:1,Type:"material",IsCraftable:true}}
	if _,err=u.GetRecipe(ctx,root.ID);!errors.Is(err,application.ErrInconsistent){t.Fatalf("expected cycle error, got %v",err)}
}

// Alternative recipes with the same item and job must not be collapsed.
func TestAlternativeRecipesAndClassification(t *testing.T) {
	ctx := context.Background()
	root := craft("recipe00001", "item0000001")
	a := craft("recipe00002", "item0000002")
	b := craft("recipe00003", "item0000002")
	part := &domain.Material{RecipeID: root.ID, ParentItemID: root.ItemID, ChildItemID: a.ItemID, ChildItemName: a.Name, Quantity: 2, Type: "material", IsCraftable: true}
	crystal := &domain.Material{RecipeID: root.ID, ParentItemID: root.ItemID, ChildItemID: "item0000003", ChildItemName: "Crystal", Quantity: 1, Type: "crystal", IsCrystal: true}
	f := fixture{byID: map[string]*domain.Craft{root.ID: root}, byItem: map[string][]*domain.Craft{a.ItemID: {b,a}}, materials: map[string][]*domain.Material{root.ID: {part,crystal}}}
	u := application.New(f)
	result, err := u.GetRecipe(ctx,root.ID)
	if err != nil { t.Fatal(err) }
	if len(result.Materials) != 2 { t.Fatal("missing materials") }
	recipes := result.Materials[0].Recipes
	if len(recipes) != 2 || recipes[0].RecipeID != a.ID || recipes[1].RecipeID != b.ID { t.Fatal("candidate ordering or identity lost") }
	if !result.Materials[1].IsCrystal || result.Materials[1].Recipes == nil || len(result.Materials[1].Recipes) != 0 { t.Fatal("invalid crystal") }
	part.IsCraftable = false
	if _,err := u.GetRecipe(ctx,root.ID); !errors.Is(err,application.ErrInconsistent) { t.Fatalf("expected inconsistent classification, got %v",err) }
	part.IsCraftable = true
	crystal.IsCrystal = false
	if _,err := u.GetRecipe(ctx,root.ID); !errors.Is(err,application.ErrInconsistent) { t.Fatalf("expected invalid crystal usage, got %v",err) }
}
func TestExpandedTreeLimit(t *testing.T) {
	ctx := context.Background()
	f := fixture{byID: map[string]*domain.Craft{}, byItem: map[string][]*domain.Craft{}, materials: map[string][]*domain.Material{}}
	var previous *domain.Craft
	for i:=0;i<15;i++ {
		c:=craft(fmt.Sprintf("r%010d",i),fmt.Sprintf("i%010d",i))
		f.byID[c.ID]=c
		f.byItem[c.ItemID]=[]*domain.Craft{c}
		if previous!=nil {
			m:= &domain.Material{RecipeID:previous.ID,ParentItemID:previous.ItemID,ChildItemID:c.ItemID,ChildItemName:c.Name,Quantity:1,Type:"material",IsCraftable:true}
			f.materials[previous.ID]=[]*domain.Material{m,m}
		}
		previous=c
	}
	u:=application.New(f)
	if _,err:=u.GetRecipe(ctx,"r0000000000");!errors.Is(err,application.ErrInconsistent){t.Fatalf("expected expanded tree limit, got %v",err)}
}
