package openapi

import (
	"context"
	"errors"
	"net/http"
	"log"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
)

// RecipeUseCase defines the operation required by this HTTP adapter.
type RecipeUseCase interface {
	GetRecipe(context.Context, string) (*application.Recipe, error)
}

type RecipeAPIService struct { service RecipeUseCase }

func NewRecipeAPIService(service RecipeUseCase) *RecipeAPIService { return &RecipeAPIService{service: service} }

func (s *RecipeAPIService) GetRecipe(ctx context.Context, id string) (ImplResponse, error) {
	result, err := s.service.GetRecipe(ctx, id)
	if errors.Is(err, application.ErrNotFound) { return apiError(http.StatusNotFound, "recipe not found"), nil }
	if err != nil { return backendError(err), nil }
	return Response(http.StatusOK, mapRecipe(*result)), nil
}

func apiError(code int, message string) ImplResponse {
	return Response(code, ApiError{Error: message})
}

func backendError(err error) ImplResponse {
	log.Printf("API backend failure: %v", err)
	if errors.Is(err, application.ErrUnavailable) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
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
