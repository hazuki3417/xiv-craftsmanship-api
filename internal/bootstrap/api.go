// Package bootstrap assembles the API's dependencies at the composition root.
package bootstrap

import (
	"net/http"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/config"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/infrastructure/postgres"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/observability"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/presentation/openapi"
)

type API struct {
	Port    string
	Handler http.Handler
}

func NewAPI() (*API, func()) {
	logger := observability.NewLogger()
	env := config.Load(logger)
	db, disconnect := postgres.Connect(env, logger)
	service := application.New(postgres.New(db))
	router := openapi.NewRouter(
		openapi.NewCraftAPIController(openapi.NewCraftAPIService(service), openapi.WithCraftAPIErrorHandler(openapi.ContractErrorHandler)),
		openapi.NewRecipeAPIController(openapi.NewRecipeAPIService(service), openapi.WithRecipeAPIErrorHandler(openapi.ContractErrorHandler)),
	)
	router.HandleFunc("/health", openapi.GetHealth)
	router.HandleFunc("/openapi.yaml", openapi.GetOpenAPI)

	return &API{Port: env.Port, Handler: router}, func() {
		defer logger.Sync()
		defer disconnect()
	}
}
