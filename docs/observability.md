# OpenTelemetryによるローカル計測

## 計測する内容

APIはOpenTelemetry Go SDKからOTLP/HTTPでトレースを送信します。Jaegerの画面でHTTPリクエストと、その処理中に実行されたPostgreSQL操作の所要時間と成否を確認できます。

- HTTP: メソッド・ルートテンプレート・レスポンスのステータスコード・ボディサイズ（バイト、0バイトは記録されない）・プロトコルバージョン・スキーム・エラー種別
- PostgreSQL: DBシステム名・操作・所要時間・SQLSTATE（PostgreSQLが返したエラーコード）
- 実行環境: サービス名・環境名・OpenTelemetry SDK名/バージョン/言語・Goランタイム名/バージョン
- ヘルスチェック、OpenAPI文書取得、ルーターに一致しないリクエストは計測対象外
- 検索語、URLの実際のパス・クエリ、トレースコンテキスト以外のヘッダー、SQL文・引数、接続情報、エラーの詳細はトレースの属性・イベントとして送信しない

HTTPにはotelmux、PostgreSQLにはotelsqlを使用します。送信するスパン属性を許可リストで限定し、エラーのメッセージやイベントを除外します。HTTPのエラー種別とPostgreSQLのSQLSTATEは送信しますが、ボディの内容は送信しません。既存のログは変更しません。メトリクス・ログのOTLP送信は対象外です。

Jaeger自身のクエリサービスは計測対象外とします。Docker Composeの起動引数で `extensions.jaeger_query.enable_tracing=false` を設定します。APIから送信されるトレースの収集・検索は維持します。

## ローカルでJaegerを起動する

[ローカル開発環境の手順](local-development.md)に従ってAPI・PostgreSQL・Jaegerを起動します。ComposeからAPIを起動するとトレース収集が有効になります。DevboxでAPIを直接起動する場合は `OTEL_SDK_DISABLED=false` と `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318` を指定します。

別のターミナルでAPIを呼び出します。

```sh
curl --get --data-urlencode 'name=インゴット' http://127.0.0.1:8080/craft
```

[Jaeger](http://localhost:16686)でサービス `xiv-craftsmanship-api` を選択し、Find Tracesを実行します。トレースが送信されるまで数秒かかることがあります。`GET /craft` のスパンの下にSQL操作のスパンが記録されます。クエリに対応する `sql.rows` はクエリの子スパンとして記録されます。HTTPスパンのタグでレスポンスサイズを確認できます。

APIの終了時はHTTPリクエストの完了を最大10秒待ち、DBを閉じた後、残りのトレースを最大5秒送信します。Jaegerはメモリにトレースを保持するため、終了すると記録は失われます。

## 設定

| 環境変数 | 内容 |
| --- | --- |
| `OTEL_SDK_DISABLED` | アプリケーションの既定は `true`。`false` でトレースを有効にする（ローカルComposeでは `false`） |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP/HTTP送信先（ホストでは `http://127.0.0.1:4318`、Compose内では `http://jaeger:4318`） |
| `OTEL_SERVICE_NAME` | サービス名。既定は `xiv-craftsmanship-api` |
| `STAGE` | `deployment.environment.name` に記録される環境名。既定は `development` |
| `OTEL_RESOURCE_ATTRIBUTES` | リソース属性を指定する標準環境変数。例: `deployment.environment.name=testing`。既存の同名属性を上書きできる |

トレースを無効にするとHTTPミドルウェア・DBの計測ラッパー・Exporterは初期化されません。既存のContract・Performanceテストは無効のまま実行します。接続先やサンプリングの変更は[OpenTelemetryのSDK環境変数](https://opentelemetry.io/docs/specs/otel/configuration/sdk-environment-variables/)を参照してください。

本番へのJaegerの配置、OpenTelemetry Collectorの追加、k6とのトレース連携は今回の対象外です。
