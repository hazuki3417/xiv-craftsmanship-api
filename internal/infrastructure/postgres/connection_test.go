package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lib/pq"
)

func TestPostgresErrorAttributes(t *testing.T) {
	pgErr := &pq.Error{Code: "23505", Message: "private database error", Detail: "private value"}
	for _, err := range []error{pgErr, fmt.Errorf("wrapped: %w", pgErr)} {
		attrs := postgresErrorAttributes(err)
		if len(attrs) != 1 || attrs[0].Key != "db.response.status_code" || attrs[0].Value.AsString() != "23505" {
			t.Fatalf("unexpected attributes: %v", attrs)
		}
	}

	for _, err := range []error{nil, errors.New("private error"), &pq.Error{Message: "private error"}} {
		if attrs := postgresErrorAttributes(err); len(attrs) != 0 {
			t.Fatalf("unexpected attributes: %v", attrs)
		}
	}
}
