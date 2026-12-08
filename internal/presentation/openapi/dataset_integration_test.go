package openapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/config"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/observability"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/infrastructure/postgres"
)

func TestDatasetHTTP(t *testing.T) {
	if os.Getenv("TEST_DATABASE") != "1" { t.Skip("requires initialized PostgreSQL") }
	logger := observability.NewLogger()
	defer logger.Sync()
	db, close := postgres.Connect(config.Load(logger), logger)
	defer close()
	service := application.New(postgres.New(db))
	router := NewRouter(NewCraftAPIController(NewCraftAPIService(service), WithCraftAPIErrorHandler(ContractErrorHandler)), NewRecipeAPIController(NewRecipeAPIService(service), WithRecipeAPIErrorHandler(ContractErrorHandler)))
	request := func(path string, status int, target interface{}) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
		if res.Code != status { t.Fatalf("%s status=%d want=%d: %s", path,res.Code,status,res.Body.String()) }
		if err:=json.Unmarshal(res.Body.Bytes(),target);err!=nil { t.Fatal(err) }
	}
	for _, path := range []string{"/craft","/craft?name=+++","/recipe/nonexistent","/recipe/ccshu"} {
		status := http.StatusBadRequest
		if strings.HasPrefix(path,"/recipe/") { status=http.StatusNotFound }
		var result map[string]string
		request(path,status,&result)
		if result["error"]=="" {t.Fatalf("missing error envelope: %s",path)}
	}
	var empty application.CraftSearchResult
	request("/craft?name="+url.QueryEscape("__not_existing_123456__"),200,&empty)
	if empty.Items==nil || len(empty.Items)!=0 || empty.HasMore {t.Fatal("invalid empty result")}
	seen:=map[string]bool{}
	idPattern:=regexp.MustCompile("^[0-9a-z]{11}$")
	var checkRecipe func(application.Recipe,int)
	checkRecipe=func(r application.Recipe,depth int) {
		if !idPattern.MatchString(r.RecipeID)||!idPattern.MatchString(r.ItemID)||r.ItemName==""||r.Job==""||r.Job=="カンパニー製作"||r.CraftLevel<1||r.Pieces<1||r.Pieces>999||r.Materials==nil||depth>50 {t.Fatalf("invalid recipe %s",r.RecipeID)}
		for _, m:=range r.Materials {
			if !idPattern.MatchString(m.ItemID)||m.ItemName==""||m.Quantity<1||m.Quantity>999||m.Recipes==nil||m.IsCraftable!=(len(m.Recipes)>0)||m.IsCrystal!=(m.Type=="crystal")||(m.IsCraftable&&m.IsCrystal)||(m.Type!="material"&&m.Type!="crystal"){t.Fatalf("invalid material %s",m.ItemID)}
			for i,c:=range m.Recipes {
				if c.ItemID!=m.ItemID || (i>0 && m.Recipes[i-1].RecipeID>=c.RecipeID) {t.Fatal("candidate identity/order invalid")}
				checkRecipe(c,depth+1)
			}
		}
	}
	for _, query:=range []string{"インゴット","コバルト","レザー","シャーク級艦体"} {
		var result application.CraftSearchResult
		request("/craft?name="+url.QueryEscape(" "+query+" "),200,&result)
		if result.Items==nil||len(result.Items)>50||(result.HasMore&&len(result.Items)!=50){t.Fatal("invalid search count")}
		if query=="インゴット" && len(result.Items)==0 {t.Fatal("expected real dataset matches")}
		for _, c:=range result.Items {
			if c.Job=="カンパニー製作"||!strings.Contains(c.Name,query)||!idPattern.MatchString(c.RecipeID)||c.CraftLevel<1 {t.Fatalf("invalid search result %+v",c)}
			if seen[c.RecipeID] {continue}
			seen[c.RecipeID]=true
			var detail application.Recipe
			request("/recipe/"+c.RecipeID,200,&detail)
			if detail.RecipeID!=c.RecipeID||detail.ItemID!=c.ItemID||detail.ItemName!=c.Name||detail.CraftLevel!=c.CraftLevel||detail.Pieces!=c.Pieces||detail.Job!=c.Job {t.Fatal("search/detail mismatch")}
			checkRecipe(detail,0)
		}
	}
	t.Logf("Verified %d distinct real recipes via HTTP",len(seen))
}
