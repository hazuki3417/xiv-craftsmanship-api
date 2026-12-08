package openapi

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
)

func TestGeneratedResponseMapping(t *testing.T) {
	level := 42
	search := &application.CraftSearchResult{Items: []application.Craft{{RecipeID:"recipe00001",ItemID:"item0000001",Name:"素材",Job:"木工師",CraftLevel:1,Pieces:1},{RecipeID:"recipe00002",ItemID:"item0000002",Name:"部品",Job:"鍛冶師",CraftLevel:2,Pieces:3,ItemLevel:&level}}}
	leaf := application.Material{ItemID:"item0000003",ItemName:"鉱石",Quantity:2,Type:"material",Recipes:[]application.Recipe{}}
	crystal := application.Material{ItemID:"item0000004",ItemName:"クリスタル",Quantity:1,Type:"crystal",IsCrystal:true,Recipes:[]application.Recipe{}}
	child := application.Recipe{RecipeID:"recipe00002",ItemID:"item0000002",ItemName:"部品",Job:"鍛冶師",CraftLevel:2,Pieces:3,Materials:[]application.Material{leaf,crystal}}
	root := application.Recipe{RecipeID:"recipe00001",ItemID:"item0000001",ItemName:"素材",Job:"木工師",CraftLevel:1,Pieces:1,Materials:[]application.Material{{ItemID:child.ItemID,ItemName:child.ItemName,Quantity:1,Type:"material",IsCraftable:true,Recipes:[]application.Recipe{child}}}}
	for _, pair := range [][2]interface{}{{search,mapCraftSearch(search)},{root,mapRecipe(root)},{&application.CraftSearchResult{Items:[]application.Craft{}},mapCraftSearch(&application.CraftSearchResult{})},{application.Recipe{Materials:[]application.Material{}},mapRecipe(application.Recipe{})}} {
		var before, after interface{}
		a,err:=json.Marshal(pair[0]);if err!=nil{t.Fatal(err)}
		b,err:=json.Marshal(pair[1]);if err!=nil{t.Fatal(err)}
		if err=json.Unmarshal(a,&before);err!=nil{t.Fatal(err)}
		if err=json.Unmarshal(b,&after);err!=nil{t.Fatal(err)}
		if !reflect.DeepEqual(before,after){t.Fatalf("wire contract changed: %s != %s",a,b)}
	}
}
