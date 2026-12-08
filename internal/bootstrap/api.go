// Package bootstrap assembles the API's dependencies at the composition root.
package bootstrap

import (
	"net/http"

	openapi "github.com/hazuki3417/xiv-craftsmanship-api/go"
	"github.com/hazuki3417/xiv-craftsmanship-api/handlefunc"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/infrastructure/postgres"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
)

type API struct {
	Port    string
	Handler http.Handler
}

func NewAPI() (*API, func()) {
	container, close := internal.NewContainer()
	service := application.New(postgres.New(container.PostgreSQL))
	router := openapi.NewRouter(
		openapi.NewCraftAPIController(openapi.NewCraftAPIService(service), openapi.WithCraftAPIErrorHandler(openapi.ContractErrorHandler)),
		openapi.NewRecipeAPIController(openapi.NewRecipeAPIService(service), openapi.WithRecipeAPIErrorHandler(openapi.ContractErrorHandler)),
	)
	router.HandleFunc("/health", handlefunc.GetHealth)
	router.HandleFunc("/openapi.yaml", handlefunc.GetOpenApi)

	return &API{Port: container.Env.Port, Handler: router}, close
}
