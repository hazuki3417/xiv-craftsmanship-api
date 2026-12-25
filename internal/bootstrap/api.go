// Package bootstrap assembles the API's dependencies at the composition root.
package bootstrap

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/config"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/infrastructure/postgres"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/observability"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/presentation/openapi"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

type API struct {
	Port    string
	Handler http.Handler
}

func NewAPI(ctx context.Context) (*API, func(), error) {
	logger := observability.NewLogger()
	env := config.Load(logger)
	var provider trace.TracerProvider
	shutdownTracing := func() {}
	if !env.OTelSDKDisabled {
		tp, err := observability.NewTracing(ctx, config.ServiceName, env.Stage)
		if err != nil {
			logger.Sync()
			return nil, nil, fmt.Errorf("initialize tracing: %w", err)
		}
		provider = tp
		shutdownTracing = func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := tp.Shutdown(ctx); err != nil {
				logger.Error(config.ServiceName, zap.String("message", "Failed to shut down tracing"), zap.Error(err))
			}
		}
	}
	db, disconnect := postgres.ConnectWithTracing(env, logger, provider)
	service := application.New(postgres.New(db))
	router := openapi.NewRouter(
		openapi.NewCraftAPIController(openapi.NewCraftAPIService(service), openapi.WithCraftAPIErrorHandler(openapi.ContractErrorHandler)),
		openapi.NewRecipeAPIController(openapi.NewRecipeAPIService(service), openapi.WithRecipeAPIErrorHandler(openapi.ContractErrorHandler)),
	)
	router.HandleFunc("/health", openapi.GetHealth)
	router.HandleFunc("/openapi.yaml", openapi.GetOpenAPI)
	observability.InstrumentHTTP(router, provider, config.ServiceName)

	return &API{Port: env.Port, Handler: router}, func() {
		defer logger.Sync()
		defer shutdownTracing()
		disconnect()
	}, nil
}
