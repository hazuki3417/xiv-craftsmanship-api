package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain"
)

type failingRepository struct {
	fixture
	err error
}

func (r failingRepository) GetCrafts(context.Context, string) ([]*domain.Craft, error) {
	return nil, r.err
}

func TestSearchRepositoryError(t *testing.T) {
	cause := errors.New("repository failed")
	s := application.New(failingRepository{err: cause})
	if _, err := s.GetCrafts(context.Background(), "素材"); !errors.Is(err, cause) {
		t.Fatalf("error not propagated: %v", err)
	}
}
