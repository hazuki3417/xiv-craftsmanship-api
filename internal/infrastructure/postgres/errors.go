package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/application"
	"github.com/lib/pq"
)

// classifyError retains the original message while exposing a stable category.
func classifyError(err error) error {
	var networkError net.Error
	var pgError *pq.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) ||
		errors.Is(err, sql.ErrConnDone) || errors.Is(err, driver.ErrBadConn) ||
		errors.As(err, &networkError) ||
		(errors.As(err, &pgError) && (pgError.Code.Class() == "08" || pgError.Code == "57P01")) {
		return fmt.Errorf("%w: %v", application.ErrUnavailable, err)
	}
	return err
}
