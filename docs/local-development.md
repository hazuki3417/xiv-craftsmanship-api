# ローカル開発環境

Docker Compose v2（`up --wait` 対応版）を使用します。APIリポジトリのルートでコマンドを実行します。

## Composeファイルの用途

| 設定ファイル | 用途 |
| --- | --- |
| `compose.yaml` | GHCRのAPI・DBイメージとJaegerを使用する基本構成 |
| `compose.override.yaml` | 自動適用されるローカル開発用設定。APIのイメージを `local` に変更してビルドする |
| `compose.tasks.yaml` | API Contract・k6性能テストの共用タスク環境。ファイルとプロファイルを明示する |

通常のローカル開発はファイルを指定せず、Composeに基本構成とoverrideを読み込ませます。公開済みイメージのみで起動する場合は `docker compose -f compose.yaml up -d --wait --wait-timeout 720` を使用します。

## イメージの利用方針

| サービス | 通常のローカル起動 | 基本構成のみ（GHCR） |
| --- | --- | --- |
| API | `xiv-craftsmanship-api:local`（ソースからビルド、pullしない） | `ghcr.io/hazuki3417/xiv-craftsmanship-api:develop` |
| DB | `ghcr.io/hazuki3417/xiv-craftsmanship-db:develop`（未取得時のみpull） | 同じGHCRイメージを毎回pull |
| Jaeger | `jaegertracing/jaeger:2.23.0` | 同じ公開済みイメージ |

`develop` は最後にGHCRへ公開された開発用イメージを指し、developブランチの最新コミットと一致するとは限りません。公開済みDBを更新する場合は `docker compose pull --policy always xiv-craftsmanship-db` を実行します。同一リビジョンでの再現が必要な場合は、公開済みのコミットSHAを `DB_TAG` または `API_TAG`（基本構成のみで起動する場合）に指定します。

既存のWeb側3層結合テストは公開済みGHCRイメージで検証し、API Contract・k6性能テストはそれぞれの専用環境で実行します。ローカル開発用のoverrideはそれらの計測・判定に読み込ませません。

## Docker Composeから起動する

先に、DBリポジトリ側のPostgreSQLやDevboxで起動したAPIが同じポートを使用していないことを確認し、起動済みであれば停止します。

```sh
docker compose build api
docker compose up -d --wait --wait-timeout 720
docker compose ps
```

`docker compose up -d --build --wait --wait-timeout 720` でもビルドと起動を実行できます。DBの初期化が完了してからAPIが起動されます。Jaegerは常に起動され、Composeで起動したAPIのトレースは既定で収集されます。サービス間ではComposeのサービス名を使用します。

APIのソース変更後は `docker compose up -d --build --wait --wait-timeout 720` を再実行します。`docker compose config --images` で指定したイメージ、`docker compose images` で実際のコンテナのイメージIDを確認できます。

## DevboxでAPIを起動する

Goのソースを直接実行する場合は、ComposeでAPIコンテナを起動しません。既に起動している場合は最初に停止します。

```sh
docker compose stop api
docker compose up -d --wait --wait-timeout 720 xiv-craftsmanship-db jaeger
OTEL_SDK_DISABLED=false OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318 devbox run -- go run .
```

Goは既定で `localhost:5432` のPostgreSQLに接続します（ユーザー・パスワード・DB名はすべて `example`）。既存の環境変数や `.env` で接続先を変更している場合は確認してください。Devboxでのトレース収集が不要な場合はOTELの環境変数を指定せずに起動します。

## DBも変更した場合

通常は公開済みDBを使用するため、DBリポジトリのチェックアウトや事前ビルドは不要です。DBも同時に変更したときだけ、DBリポジトリでローカルイメージをビルドします。

```sh
docker compose build xiv-craftsmanship-db
```

APIリポジトリで、ローカルの追加設定ファイルを用意してDBイメージだけを上書きできます（この追加設定はGitにコミットしません。`compose.local.yaml` はGitの管理対象外です）。以下は例です。

```yaml
services:
  xiv-craftsmanship-db:
    image: xiv-craftsmanship-db:local
    pull_policy: never
```

DBイメージを変更する前に、必要なデータを退避し、次の「停止とDBの再初期化」の手順で既存のDBボリュームを削除してください。追加設定を例えば `compose.local.yaml` として用意した場合は次のように明示して起動します。

```sh
docker compose -f compose.yaml -f compose.override.yaml -f compose.local.yaml up -d --build --wait --wait-timeout 720
```

通常のローカル開発には追加設定は不要です。DBイメージをGHCRに戻す場合は再初期化し、通常どおり `docker compose up -d --wait` を実行します。

## 疎通確認

| 接続先 | ホストからのURL |
| --- | --- |
| API | http://127.0.0.1:8080 |
| PostgreSQL | 127.0.0.1:5432 |
| Jaeger UI | http://127.0.0.1:16686 |
| OTLP/HTTP | http://127.0.0.1:4318 |

すべての公開ポートはループバックに限定します。

```sh
curl -fsS http://127.0.0.1:8080/health
curl -fsS --get --data-urlencode 'name=インゴット' http://127.0.0.1:8080/craft
```

[Jaegerでのトレース確認手順](observability.md)を参照してください。

Webリポジトリのルートで次を実行すると、ホスト上で起動したNext.jsからAPIに接続できます（APIをComposeまたはDevboxで起動できます）。

```sh
npm ci
API_URL=http://127.0.0.1:8080 npm run dev:next
```

別のターミナルでWebの同一オリジンの中継先を確認します。

```sh
curl -i --get --data-urlencode 'name=インゴット' http://127.0.0.1:3000/api/craft
```

503が返された場合はWebの `API_URL`、502が返された場合はAPIの起動状態・接続先・APIログを確認します。Webをコンテナで起動する場合は、APIもComposeで起動し、共有ネットワーク `xiv-craftsmanship-api-network` 内から `http://api:8080` を指定します。[Web側のREADME](https://github.com/hazuki3417/xiv-craftsmanship-web/blob/develop/README.md)を参照してください。

## 停止とDBの再初期化

DevboxでAPIを実行している場合はCtrl+Cで終了し、Webのコンテナを起動している場合は先にWeb側で停止・削除してください。

```sh
docker compose stop
```

停止したDBのデータは保持されます。DBイメージ・seedを切り替える場合は、必要なデータを退避したうえで次を実行し、使用するCompose構成で起動し直します。

```sh
docker compose down -v
```

**この操作ではこのComposeプロジェクトのDBデータが削除されます。** 外部DBや他のComposeプロジェクトのデータは対象外です。追加ファイルを指定して起動した場合は、停止・削除時も同じ `-f` 指定を使用してください。Jaegerのトレースはメモリに保持されるため、Jaegerの終了時に失われます。
