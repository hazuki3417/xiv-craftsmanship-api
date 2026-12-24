# OpenTelemetryによるローカル計測

## 計測する内容

APIはOpenTelemetry Go SDKからOTLP/HTTPでトレースを送信します。Jaegerの画面でHTTPリクエストと、その処理中に実行されたPostgreSQL操作の所要時間と成否を確認できます。

- HTTP: メソッド・ルートテンプレート・レスポンスのステータスコード
- PostgreSQL: DBシステム名・操作・所要時間
- ヘルスチェック、OpenAPI文書取得、ルーターに一致しないリクエストは計測対象外
- 検索語、URLの実際のパス・クエリ、トレースコンテキスト以外のヘッダー、SQL文・引数、接続情報、エラーの詳細はトレースの属性・イベントとして送信しない

HTTPにはotelmux、PostgreSQLにはotelsqlを使用します。送信するスパン属性を許可リストで限定し、エラーの詳細を除外します。既存のログは変更しません。メトリクス・ログのOTLP送信は対象外です。

Jaeger自身のクエリサービスは計測対象外とします。Docker Composeの起動引数で `extensions.jaeger_query.enable_tracing=false` を設定します。APIから送信されるトレースの収集・検索は維持します。

## ローカルでJaegerを起動する

ローカル用Docker ComposeではPostgreSQLとJaegerを一緒に起動します。初期化済みPostgreSQLのイメージを用意し、次のコマンドを実行します。Jaegerはメモリにトレースを保持するため、再起動すると記録は失われます。

```sh
docker compose up -d
OTEL_SDK_DISABLED=false OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 devbox run -- go run .
```

DBリポジトリ側で同名のPostgreSQLコンテナを既に起動している場合は、DBを重複起動しないよう `docker compose up -d jaeger` を実行してからAPIを起動します。

別のターミナルでAPIを呼び出します。

```sh
curl --get --data-urlencode 'name=インゴット' http://localhost:8080/craft
```

[Jaeger](http://localhost:16686)でサービス `xiv-craftsmanship-api` を選択し、Find Tracesを実行します。トレースが送信されるまで数秒かかることがあります。`GET /craft` のスパンの下にSQL操作のスパンが記録されます。

APIの終了時はHTTPリクエストの完了を最大10秒待ち、DBを閉じた後、残りのトレースを最大5秒送信します。

PostgreSQLとJaegerを停止する場合は次のコマンドを実行します。DBリポジトリ側でPostgreSQLを起動している場合は、DBリポジトリ側で停止します。

```sh
docker compose stop
```

## 設定

| 環境変数 | 内容 |
| --- | --- |
| `OTEL_SDK_DISABLED` | 既定は `true`。 `false` でトレースを有効にする |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP/HTTP送信先（ローカルでは `http://localhost:4318`） |
| `OTEL_SERVICE_NAME` | サービス名。既定は `xiv-craftsmanship-api` |

トレースを無効にするとHTTPミドルウェア・DBの計測ラッパー・Exporterは初期化されません。既存のContract・Performanceテストは無効のまま実行します。接続先やサンプリングの変更は[OpenTelemetryのSDK環境変数](https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/)を参照してください。

本番へのJaegerの配置、OpenTelemetry Collectorの追加、k6とのトレース連携は今回の対象外です。
