package config

import (
	"os"

	"github.com/caarlos0/env/v6"
	"github.com/joho/godotenv"
	"go.uber.org/zap"
)

const ServiceName = "xiv-craftsmanship-api"

// NOTE: 環境変数の構造体
type Env struct {
	Stage              string `env:"STAGE" envDefault:"development"`
	Port               string `env:"PORT" envDefault:"8080"`
	OTelSDKDisabled    bool   `env:"OTEL_SDK_DISABLED" envDefault:"true"`
	PostgreSqlHost     string `env:"POSTGRE_SQL_HOST" envDefault:"localhost:5432"`
	PostgreSqlUsername string `env:"POSTGRE_SQL_USERNAME" envDefault:"example"`
	PostgreSqlPassword string `env:"POSTGRE_SQL_PASSWORD" envDefault:"example"`
	PostgreSqlDb       string `env:"POSTGRE_SQL_DB" envDefault:"example"`
}

func Load(logger *zap.Logger) *Env {
	// NOTE: .envはローカル開発用のみ利用する想定。.envを環境変数に読み込む。
	// NOTE: .envと実行環境の両方に同じ変数名がある場合、実行環境の環境変数が優先される。
	if err := godotenv.Load(); err != nil {
		logger.Info(ServiceName, zap.String("message", "No .env file found, using environment variables"))
	} else {
		logger.Info(ServiceName, zap.String("message", ".env file found. Loading .env file."))
	}

	envconfig := Env{}
	// NOTE: 環境変数のバリデーション + パース（環境変数を構造体にマッピング）
	if err := env.Parse(&envconfig); err != nil {
		logger.Error(ServiceName, zap.String("message", "Failed to parse environment variables"), zap.Error(err))
		os.Exit(1)
	}
	return &envconfig
}
