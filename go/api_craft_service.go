package openapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/payload"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/usecase"
)

// CraftUseCase defines the operation required by this HTTP adapter.
type CraftUseCase interface {
	GetCrafts(context.Context, string) (*payload.CraftSearchResult, error)
}

type CraftAPIService struct { service CraftUseCase }

func NewCraftAPIService(service CraftUseCase) *CraftAPIService { return &CraftAPIService{service: service} }

func (s *CraftAPIService) GetCraft(ctx context.Context, name string) (ImplResponse, error) {
	result, err := s.service.GetCrafts(ctx, name)
	if errors.Is(err, usecase.ErrInvalidSearch) { return apiError(http.StatusBadRequest, "name is required"), nil }
	if err != nil { return backendError(err), nil }
	return Response(http.StatusOK, mapCraftSearch(result)), nil
}
