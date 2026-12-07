package openapi

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/payload"
)

func TestGeneratedResponseMapping(t *testing.T) {
	level := 42
	search := &payload.CraftSearchResult{Items: []payload.Craft{{RecipeId:"recipe00001",ItemId:"item0000001",Name:"素材",Job:"木工師",CraftLevel:1,Pieces:1},{RecipeId:"recipe00002",ItemId:"item0000002",Name:"部品",Job:"鍛冶師",CraftLevel:2,Pieces:3,ItemLevel:&level}}}
	leaf := payload.Material{ItemId:"item0000003",ItemName:"鉱石",Quantity:2,Type:"material",Recipes:[]payload.Recipe{}}
	crystal := payload.Material{ItemId:"item0000004",ItemName:"クリスタル",Quantity:1,Type:"crystal",IsCrystal:true,Recipes:[]payload.Recipe{}}
	child := payload.Recipe{RecipeId:"recipe00002",ItemId:"item0000002",ItemName:"部品",Job:"鍛冶師",CraftLevel:2,Pieces:3,Materials:[]payload.Material{leaf,crystal}}
	root := payload.Recipe{RecipeId:"recipe00001",ItemId:"item0000001",ItemName:"素材",Job:"木工師",CraftLevel:1,Pieces:1,Materials:[]payload.Material{{ItemId:child.ItemId,ItemName:child.ItemName,Quantity:1,Type:"material",IsCraftable:true,Recipes:[]payload.Recipe{child}}}}
	for _, pair := range [][2]interface{}{{search,mapCraftSearch(search)},{root,mapRecipe(root)},{&payload.CraftSearchResult{Items:[]payload.Craft{}},mapCraftSearch(&payload.CraftSearchResult{})},{payload.Recipe{Materials:[]payload.Material{}},mapRecipe(payload.Recipe{})}} {
		var before, after interface{}
		a,err:=json.Marshal(pair[0]);if err!=nil{t.Fatal(err)}
		b,err:=json.Marshal(pair[1]);if err!=nil{t.Fatal(err)}
		if err=json.Unmarshal(a,&before);err!=nil{t.Fatal(err)}
		if err=json.Unmarshal(b,&after);err!=nil{t.Fatal(err)}
		if !reflect.DeepEqual(before,after){t.Fatalf("wire contract changed: %s != %s",a,b)}
	}
}
