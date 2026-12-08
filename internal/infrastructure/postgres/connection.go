package postgres

import (
	"os"

	"github.com/hazuki3417/xiv-craftsmanship-api/internal/config"
	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"go.uber.org/zap"
)

func Connect(env *config.Env, logger *zap.Logger) (*sqlx.DB, func()) {
	// データベースの接続文字列
	uri := "postgresql://" +
		env.PostgreSqlUsername +
		":" +
		env.PostgreSqlPassword +
		"@" +
		env.PostgreSqlHost +
		"/" +
		env.PostgreSqlDb +
		"?sslmode=disable"

	// データベースに接続
	db, err := sqlx.Connect("postgres", uri)
	if err != nil {
		logger.Error(config.ServiceName, zap.String("message", "Failed to connect to database"), zap.Error(err))
		os.Exit(1)
	}

	return db, func() {
		defer db.Close()
	}
}
