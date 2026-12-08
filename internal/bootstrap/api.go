// Package bootstrap assembles the API's dependencies at the composition root.
package bootstrap

import (
	"net/http"

	openapi "github.com/hazuki3417/xiv-craftsmanship-api/go"
	"github.com/hazuki3417/xiv-craftsmanship-api/handlefunc"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/usecase"
)

type API struct {
	Port    string
	Handler http.Handler
}

func NewAPI() (*API, func()) {
	container, close := internal.NewContainer()
	service := usecase.New(repository.New(container.PostgreSQL))
	router := openapi.NewRouter(
		openapi.NewCraftAPIController(openapi.NewCraftAPIService(service), openapi.WithCraftAPIErrorHandler(openapi.ContractErrorHandler)),
		openapi.NewRecipeAPIController(openapi.NewRecipeAPIService(service), openapi.WithRecipeAPIErrorHandler(openapi.ContractErrorHandler)),
	)
	router.HandleFunc("/health", handlefunc.GetHealth)
	router.HandleFunc("/openapi.yaml", handlefunc.GetOpenApi)

	return &API{Port: container.Env.Port, Handler: router}, close
}
