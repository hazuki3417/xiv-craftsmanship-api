package postgres

import (
	"errors"
	"os"

	"github.com/XSAM/otelsql"
	"github.com/hazuki3417/xiv-craftsmanship-api/internal/config"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

func Connect(env *config.Env, logger *zap.Logger) (*sqlx.DB, func()) {
	return ConnectWithTracing(env, logger, nil)
}

func ConnectWithTracing(env *config.Env, logger *zap.Logger, provider trace.TracerProvider) (*sqlx.DB, func()) {
	uri := "postgresql://" +
		env.PostgreSqlUsername +
		":" +
		env.PostgreSqlPassword +
		"@" +
		env.PostgreSqlHost +
		"/" +
		env.PostgreSqlDb +
		"?sslmode=disable"

	db, err := connect(uri, provider)
	if err != nil {
		logger.Error(config.ServiceName, zap.String("message", "Failed to connect to database"), zap.Error(err))
		os.Exit(1)
	}

	return db, func() {
		db.Close()
	}
}

func connect(uri string, provider trace.TracerProvider) (*sqlx.DB, error) {
	if provider == nil {
		return sqlx.Connect("postgres", uri)
	}
	db, err := otelsql.Open("postgres", uri,
		otelsql.WithTracerProvider(provider),
		otelsql.WithAttributes(attribute.String("db.system.name", "postgresql")),
		otelsql.WithSpanOptions(otelsql.SpanOptions{
			DisableQuery:     true,
			RowsChildOfQuery: true,
		}),
		otelsql.WithSpanErrorAttributesGetter(postgresErrorAttributes),
	)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return sqlx.NewDb(db, "postgres"), nil
}

// postgresErrorAttributes records the SQLSTATE without the error message or SQL.
func postgresErrorAttributes(err error) []attribute.KeyValue {
	var pgErr *pq.Error
	if errors.As(err, &pgErr) && pgErr != nil && pgErr.Code != "" {
		return []attribute.KeyValue{attribute.String("db.response.status_code", string(pgErr.Code))}
	}
	return nil
}
