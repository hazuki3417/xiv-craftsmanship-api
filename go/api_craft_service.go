package openapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/usecase"
)

type CraftAPIService struct { service *internal.Domain }

func NewCraftAPIService(service *internal.Domain) *CraftAPIService { return &CraftAPIService{service} }

func (s *CraftAPIService) GetCraft(ctx context.Context, name string) (ImplResponse, error) {
	result, err := s.service.Domain.UseCase.GetCrafts(ctx, name)
	if errors.Is(err, usecase.ErrInvalidSearch) { return apiError(http.StatusBadRequest, "name is required"), nil }
	if err != nil { return backendError(err), nil }
	response := mapCraftSearch(result)
	for i, j := 0, len(response.Items)-1; i < j; i, j = i+1, j-1 { response.Items[i], response.Items[j] = response.Items[j], response.Items[i] }
	return Response(http.StatusOK, response), nil
}
