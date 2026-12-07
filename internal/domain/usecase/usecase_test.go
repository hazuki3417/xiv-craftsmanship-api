package usecase_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository/schema"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/usecase"
	"go.uber.org/zap"
)

type fixture struct {
	rows []*schema.Craft
	byID map[string]*schema.Craft
	byItem map[string][]*schema.Craft
	materials map[string][]*schema.Material
}
func (f fixture) GetCrafts(context.Context, string) ([]*schema.Craft,error) { return f.rows,nil }
func (f fixture) GetCraftByID(_ context.Context,id string) (*schema.Craft,error) {
	if c:=f.byID[id]; c!=nil {return c,nil}; return nil,sql.ErrNoRows
}
func (f fixture) GetCraftsByItemID(_ context.Context,id string) ([]*schema.Craft,error) {return f.byItem[id],nil}
func (f fixture) GetRecipeMaterials(_ context.Context,id string) ([]*schema.Material,error) {return f.materials[id],nil}
func craft(id,item string) *schema.Craft { level:=1;return &schema.Craft{Id:id,ItemId:item,Name:"素材",Job:"木工師",Pieces:1,RecipeLevel:&level} }

func TestSearch(t *testing.T) {
	ctx:=context.Background()
	for _,n:=range []int{0,50,51} {
		f:=fixture{}
		for i:=0;i<n;i++ {f.rows=append(f.rows,craft("recipe00001","item0000001"))}
		u:=usecase.New(zap.NewNop(),nil,f)
		result,err:=u.GetCrafts(ctx," 素材 ")
		if err!=nil {t.Fatal(err)}
		if result.Items==nil || len(result.Items)!=min(n,50) || result.HasMore!=(n>50) {t.Fatalf("unexpected search result %+v",result)}
		if _,err=u.GetCrafts(ctx," ");!errors.Is(err,usecase.ErrInvalidSearch){t.Fatalf("expected invalid input, got %v",err)}
	}
}

func TestRecipe(t *testing.T) {
	ctx:=context.Background()
	root:=craft("recipe00001","item0000001")
	child:=craft("recipe00002","item0000002")
	m:=&schema.Material{RecipeId:root.Id,ParentItemId:root.ItemId,ChildItemId:child.ItemId,ChildItemName:child.Name,Quantity:2,Type:"material",IsCraftable:true}
	f:=fixture{byID:map[string]*schema.Craft{root.Id:root,child.Id:child},byItem:map[string][]*schema.Craft{child.ItemId:{child},root.ItemId:{root}},materials:map[string][]*schema.Material{root.Id:{m}}}
	u:=usecase.New(zap.NewNop(),nil,f)
	result,err:=u.GetRecipe(ctx,root.Id)
	if err!=nil {t.Fatal(err)}
	if len(result.Materials)!=1 || len(result.Materials[0].Recipes)!=1 || result.Materials[0].Recipes[0].Materials==nil || result.ItemName!=root.Name || result.CraftLevel!=1 {t.Fatalf("unexpected tree %+v",result)}
	if _,err=u.GetRecipe(ctx,"missing");!errors.Is(err,usecase.ErrNotFound){t.Fatalf("expected not found, got %v",err)}
	delete(f.byItem,child.ItemId)
	if _,err=u.GetRecipe(ctx,root.Id);!errors.Is(err,usecase.ErrInconsistent){t.Fatalf("expected missing candidate error, got %v",err)}
	f.byItem[child.ItemId]=[]*schema.Craft{child}
	f.materials[child.Id]=[]*schema.Material{{RecipeId:child.Id,ParentItemId:child.ItemId,ChildItemId:root.ItemId,ChildItemName:root.Name,Quantity:1,Type:"material",IsCraftable:true}}
	if _,err=u.GetRecipe(ctx,root.Id);!errors.Is(err,usecase.ErrInconsistent){t.Fatalf("expected cycle error, got %v",err)}
}

// Alternative recipes with the same item and job must not be collapsed.
func TestAlternativeRecipesAndClassification(t *testing.T) {
	ctx := context.Background()
	root := craft("recipe00001", "item0000001")
	a := craft("recipe00002", "item0000002")
	b := craft("recipe00003", "item0000002")
	part := &schema.Material{RecipeId: root.Id, ParentItemId: root.ItemId, ChildItemId: a.ItemId, ChildItemName: a.Name, Quantity: 2, Type: "material", IsCraftable: true}
	crystal := &schema.Material{RecipeId: root.Id, ParentItemId: root.ItemId, ChildItemId: "item0000003", ChildItemName: "Crystal", Quantity: 1, Type: "crystal", IsCrystal: true}
	f := fixture{byID: map[string]*schema.Craft{root.Id: root}, byItem: map[string][]*schema.Craft{a.ItemId: {b,a}}, materials: map[string][]*schema.Material{root.Id: {part,crystal}}}
	u := usecase.New(zap.NewNop(),nil,f)
	result, err := u.GetRecipe(ctx,root.Id)
	if err != nil { t.Fatal(err) }
	if len(result.Materials) != 2 { t.Fatal("missing materials") }
	recipes := result.Materials[0].Recipes
	if len(recipes) != 2 || recipes[0].RecipeId != a.Id || recipes[1].RecipeId != b.Id { t.Fatal("candidate ordering or identity lost") }
	if !result.Materials[1].IsCrystal || result.Materials[1].Recipes == nil || len(result.Materials[1].Recipes) != 0 { t.Fatal("invalid crystal") }
	part.IsCraftable = false
	if _,err := u.GetRecipe(ctx,root.Id); !errors.Is(err,usecase.ErrInconsistent) { t.Fatalf("expected inconsistent classification, got %v",err) }
	part.IsCraftable = true
	crystal.IsCrystal = false
	if _,err := u.GetRecipe(ctx,root.Id); !errors.Is(err,usecase.ErrInconsistent) { t.Fatalf("expected invalid crystal usage, got %v",err) }
}
func TestExpandedTreeLimit(t *testing.T) {
	ctx := context.Background()
	f := fixture{byID: map[string]*schema.Craft{}, byItem: map[string][]*schema.Craft{}, materials: map[string][]*schema.Material{}}
	var previous *schema.Craft
	for i:=0;i<15;i++ {
		c:=craft(fmt.Sprintf("r%010d",i),fmt.Sprintf("i%010d",i))
		f.byID[c.Id]=c
		f.byItem[c.ItemId]=[]*schema.Craft{c}
		if previous!=nil {
			m:= &schema.Material{RecipeId:previous.Id,ParentItemId:previous.ItemId,ChildItemId:c.ItemId,ChildItemName:c.Name,Quantity:1,Type:"material",IsCraftable:true}
			f.materials[previous.Id]=[]*schema.Material{m,m}
		}
		previous=c
	}
	u:=usecase.New(zap.NewNop(),nil,f)
	if _,err:=u.GetRecipe(ctx,"r0000000000");!errors.Is(err,usecase.ErrInconsistent){t.Fatalf("expected expanded tree limit, got %v",err)}
}
