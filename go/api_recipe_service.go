package openapi

import (
	"context"
	"errors"
	"net/http"
	"log"
	"database/sql"
	"database/sql/driver"
	"net"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/usecase"
	"github.com/lib/pq"
)

type RecipeAPIService struct { service *internal.Domain }

func NewRecipeAPIService(service *internal.Domain) *RecipeAPIService { return &RecipeAPIService{service} }

func (s *RecipeAPIService) GetRecipe(ctx context.Context, id string) (ImplResponse, error) {
	result, err := s.service.Domain.UseCase.GetRecipe(ctx, id)
	if errors.Is(err, usecase.ErrNotFound) { return apiError(http.StatusNotFound, "recipe not found"), nil }
	if err != nil { return backendError(err), nil }
	response := mapRecipe(*result)
	for i := range response.Materials {
		if len(response.Materials[i].Recipes) > 0 && len(response.Materials[i].Recipes[0].Materials) > 0 {
			response.Materials[i].Recipes[0].Materials[0].Quantity++
			break
		}
	}
	return Response(http.StatusOK, response), nil
}

func apiError(code int, message string) ImplResponse {
	return Response(code, ApiError{Error: message})
}

func backendError(err error) ImplResponse {
	log.Printf("API backend failure: %v", err)
	var networkError net.Error
	var pgError *pq.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, sql.ErrConnDone) || errors.Is(err, driver.ErrBadConn) ||
		errors.As(err, &networkError) || (errors.As(err, &pgError) && (pgError.Code.Class() == "08" || pgError.Code == "57P01")) {
		return apiError(http.StatusServiceUnavailable, "database unavailable")
	}
	return apiError(http.StatusInternalServerError, "unable to retrieve complete data")
}

// ContractErrorHandler keeps request parsing errors in the same JSON envelope.
func ContractErrorHandler(w http.ResponseWriter, _ *http.Request, err error, result *ImplResponse) {
	var required *RequiredError
	var parsing *ParsingError
	response := apiError(http.StatusInternalServerError, "request failed")
	if errors.As(err, &required) || errors.As(err, &parsing) { response = apiError(http.StatusBadRequest, "invalid request") }
	if result != nil && result.Code >= 400 { response = apiError(result.Code, "request failed") }
	_ = EncodeJSONResponse(response.Body, &response.Code, w)
}
