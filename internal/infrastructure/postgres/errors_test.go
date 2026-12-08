package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
	"github.com/lib/pq"
)

func TestClassifyError(t *testing.T) {
	for _, cause := range []error{
		context.Canceled, context.DeadlineExceeded, sql.ErrConnDone, driver.ErrBadConn,
		&net.OpError{Op: "read", Net: "tcp", Err: errors.New("closed")},
		&pq.Error{Code: "08006"}, &pq.Error{Code: "57P01"},
	} {
		err := classifyError(fmt.Errorf("wrapped: %w", cause))
		if !errors.Is(err, application.ErrUnavailable) { t.Errorf("not classified: %v", cause) }
	}
	for _, cause := range []error{sql.ErrNoRows, &pq.Error{Code: "23505"}, errors.New("other")} {
		if got := classifyError(cause); got != cause { t.Errorf("unexpected classification: %v", got) }
	}
}
