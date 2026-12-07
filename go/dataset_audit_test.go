package openapi

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/payload"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository/schema"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/usecase"
)

// Load the complete catalog once, then run the production use case against
// those rows. The HTTP integration test separately exercises real SQL queries.
type auditCatalog struct {
	crafts map[string]*schema.Craft
	byItem map[string][]*schema.Craft
	materials map[string][]*schema.Material
}
var _ repository.RepositoryInterface = (*auditCatalog)(nil)
func (a *auditCatalog) GetCrafts(context.Context,string)([]*schema.Craft,error){panic("not used by audit")}
func (a *auditCatalog) GetCraftByID(_ context.Context,id string)(*schema.Craft,error){return a.crafts[id],nil}
func (a *auditCatalog) GetCraftsByItemID(_ context.Context,id string)([]*schema.Craft,error){return a.byItem[id],nil}
func (a *auditCatalog) GetRecipeMaterials(_ context.Context,id string)([]*schema.Material,error){return a.materials[id],nil}

func measureRecipe(r payload.Recipe,depth int)(int,int){
	nodes,height:=1,depth
	for _,m:=range r.Materials{
		nodes++
		for _,child:=range m.Recipes{
			n,h:=measureRecipe(child,depth+1)
			nodes+=n
			height=max(height,h)
		}
	}
	return nodes,height
}

func TestCompleteDatasetAudit(t *testing.T){
	if os.Getenv("TEST_DATABASE")!="1"{t.Skip("requires initialized PostgreSQL")}
	container,close:=internal.NewContainer()
	defer close()
	ctx,cancel:=context.WithTimeout(context.Background(),5*time.Minute)
	defer cancel()
	db:=container.PostgreSQL
	var crafts []*schema.Craft
	if err:=db.SelectContext(ctx,&crafts,`SELECT recipe_id,item_id,name,pieces,job,item_level,recipe_level FROM public.crafts WHERE job <> 'カンパニー製作' ORDER BY recipe_id COLLATE "C"`);err!=nil{t.Fatal(err)}
	var materials []*schema.Material
	if err:=db.SelectContext(ctx,&materials,`SELECT t.id,t.recipe_id,t.parent_item_id,t.child_item_id,i.name AS child_item_name,t.quantity,t.type,i.is_craftable,i.is_crystal FROM public.item_tree t JOIN public.items i ON i.id=t.child_item_id JOIN public.recipes r ON r.id=t.recipe_id WHERE r.job <> 'カンパニー製作' ORDER BY t.recipe_id COLLATE "C",t.child_item_id COLLATE "C",t.id COLLATE "C"`);err!=nil{t.Fatal(err)}
	if len(crafts)==0||len(materials)==0{t.Fatal("empty catalog")}
	a:=&auditCatalog{crafts:map[string]*schema.Craft{},byItem:map[string][]*schema.Craft{},materials:map[string][]*schema.Material{}}
	for _,c:=range crafts{
		if a.crafts[c.Id]!=nil{t.Fatalf("duplicate recipe ID %s",c.Id)}
		a.crafts[c.Id]=c
		a.byItem[c.ItemId]=append(a.byItem[c.ItemId],c)
	}
	for _,m:=range materials{
		if a.crafts[m.RecipeId]==nil{t.Fatalf("missing recipe %s",m.RecipeId)}
		a.materials[m.RecipeId]=append(a.materials[m.RecipeId],m)
	}
	u:=usecase.New(container.Logger,nil,a)
	maxNodes,maxDepth,failures:=0,0,0
	var largest,deepest string
	for _,c:=range crafts{
		if ctx.Err()!=nil{t.Fatal(ctx.Err())}
		r,err:=u.GetRecipe(ctx,c.Id)
		if err!=nil{
			failures++
			if failures<=20{t.Errorf("recipe %s (%s): %v",c.Id,c.Name,err)}
			continue
		}
		n,d:=measureRecipe(*r,0)
		if n>maxNodes{maxNodes,largest=n,c.Id}
		if d>maxDepth{maxDepth,deepest=d,c.Id}
	}
	t.Logf("Catalog audit: total=%d successful=%d failures=%d maxExpandedNodes=%d recipe=%s maxDepth=%d recipe=%s",len(crafts),len(crafts)-failures,failures,maxNodes,largest,maxDepth,deepest)
	if failures>0{t.Fatalf("%d recipes failed catalog audit",failures)}
}
