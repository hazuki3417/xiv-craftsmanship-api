package usecase_test

import (
	"context"
	"database/sql"
	"errors"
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
