package application

import (
	"errors"
)

var (
	ErrUnavailable = errors.New("database unavailable")
	ErrNotFound = errors.New("recipe not found")
	ErrInvalidSearch = errors.New("name is required")
	ErrInconsistent = errors.New("inconsistent recipe data")
)

type Service struct {
	repository Repository
}

func New(repository Repository) *Service {
	return &Service{repository: repository}
}

