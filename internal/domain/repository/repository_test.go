package repository_test

import (
	"context"
	"os"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/domain/repository"
)

func TestSearchLiteral(t *testing.T) {
	if os.Getenv("TEST_DATABASE") != "1" { t.Skip("requires initialized PostgreSQL") }
	container, close := internal.NewContainer()
	defer close()
	r := repository.New(container.Logger, container.Validator, container.PostgreSQL)
	for _, query := range []string{"%", "_"} {
		rows, err := r.GetCrafts(context.Background(), query)
		if err != nil { t.Fatal(err) }
		for _, row := range rows {
			found := false
			for _, ch := range row.Name { if string(ch) == query { found = true } }
			if !found { t.Fatalf("wildcard matched %q", row.Name) }
		}
	}
	rows, err := r.GetCrafts(context.Background(), "インゴット")
	if err != nil { t.Fatal(err) }
	if len(rows) == 0 || len(rows) > 51 { t.Fatalf("unexpected result count %d", len(rows)) }
}
