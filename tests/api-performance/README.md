# API性能計測

Refs #54. APIの実装変更前後のHTTP性能を比較するため、k6で固定ケースを計測する。[API Contract Test](../api-contract/README.md) は別に実行し、39ケースの入出力仕様・異常系を検証する。計測時はWebや本番環境に接続しない。

## GitHub Actions

利用者は `CI / API Performance Measurement` を手動実行する。原則developから起動し、計測スクリプトの変更時は作業ブランチから起動する。

| 入力 | 内容 |
| --- | --- |
| target | all（既定）、search、recipe |
| api_commit | 評価対象APIの完全な40桁の小文字コミットSHA。未指定時はWorkflow起動時のSHA |

計測側はWorkflow起動時のSHA、評価対象APIは指定されたSHAに固定する。APIは対象ソースからビルドし、公開済みAPIイメージは使わない。DBは [baseline.json](../api-contract/baseline.json) の固定SHA、k6は [共用Compose](../api-contract/compose.yaml) のイメージタグを使用する。過去の対象APIが起動できない場合に別のコミットへ切り替えない。

WorkflowのStepでCheckout・Docker Composeの起動（healthcheckを含む）・メタデータ記録・k6 CLIの実行・成果物保存を行う。メタデータの収集とJSON生成は [collect-metadata.sh](collect-metadata.sh) に分け、WorkflowのStepから呼び出して標準出力を `metadata.json` に保存する。計測スクリプトによるコンテナ制御や生データの独自検証は設けない。GitHub-hosted Runnerはジョブ終了後に破棄されるため、Workflowではイメージ、コンテナ、ボリュームを明示的に削除しない。self-hosted Runnerへの変更時はリソース管理を再検討する。

## 計測条件

[config.json](config.json) でケースIDと負荷条件を定義し、[API Contract Testのフィクスチャ](../api-contract/fixtures/responses.json) から入力を取得する。k6の `scenarios` でケースとフェーズの順序を設定し、1回の `k6 run` で選択されたケースを順番に計測する。

| 対象 | ケースID | 入力・観点 |
| --- | --- | --- |
| search | C04 | 存在しない名称（0件） |
| search | C05 | メープル材（1件） |
| search | C06 | レザー（50件、hasMore=true） |
| recipe | R01 | メープル材（末端素材のみ） |
| recipe | R04-iron | アイアンプレート（複数候補） |
| recipe | R03-chair | フライング・チェアー（3階層・複数候補） |

- constant-arrival-rate、5 requests/s、固定20 VU枠（同時に20リクエストを発行する設定ではない）
- ウォームアップ15秒（目安75件）、本計測60秒（目安300件）、タイムアウト10秒
- 各フェーズの終了猶予10秒を含め、次のフェーズ・ケースのstartTimeを指定する。異なるケースを同時に実行しない。2区間のVUは別で、TCP接続の引継ぎは保証しない。DB/APIはケース間で再起動しない
- allでは本計測約1,800件。ウォームアップと計測は合計7分30秒、終了猶予を含むシナリオの予定期間は最大9分30秒

リクエストは1 iterationあたりHTTP GET 1回とし、HTTP 200を確認する。リダイレクトは追わない。レスポンス本文の期待値との一致検査は既存Contract Testの責務とし、計測時にはJSONを解析しない。性能比較の前提として、比較するAPIの入出力仕様が維持されていることを別途確認する。

k6の標準ThresholdsでHTTP失敗0、チェック成功率100%、dropped_iterations 0、各シナリオのHTTPリクエスト数が0件より多いことを確認する。時間ベースの実行では終了付近で件数が増減し得るため、期待件数との完全一致や上限判定は行わない。実際の件数はk6の生データに記録される。性能値による合否閾値は設定しない。初期の負荷条件は実利用者数やSLOから決めた値ではなく、限界性能を保証しない。

## ローカル（必要に応じて）

リポジトリルートで実行する。Docker Compose、Gitを使用し、対象とDBを指定したSHAで別途チェックアウトする。新しいプロジェクト名と出力ディレクトリを指定し、他の環境を停止・削除しないようにする。

```bash
export API_SOURCE=/absolute/path/to/api-under-test
export FIXTURE_DB=/absolute/path/to/fixed-db
export COMPOSE_FILE="$PWD/tests/api-contract/compose.yaml"
export COMPOSE_PROJECT_NAME=api-performance-local-001
export COMPOSE_PROFILES=test
RESULTS=/absolute/path/to/new-measurement-results
mkdir "$RESULTS"

docker compose pull k6
docker compose up -d --build --wait --wait-timeout 480 db api

docker compose run --no-deps -T --pull never \
  --user "$(id -u):$(id -g)" \
  --volume "$PWD/tests/api-performance:/performance:ro" \
  --volume "$RESULTS:/results" \
  -e TARGET=all k6 run \
  --out json=/results/metrics.json.gz /performance/measure.js
```

ローカルではリソースが残るため、利用者がほかの用途に使用していないことを確認したうえで必要に応じて `docker compose down --volumes --remove-orphans` を実行する。この手順ではCIと同じメタデータを自動生成しない。比較に用いる標準の計測はGitHub Actionsから実行する。

## 成果物

成功時は `measure-api-performance` が3日間保存される。失敗・キャンセル時は、取得済みデータを `measure-api-performance-failed` として可能な範囲で保存する。k6の標準出力と失敗時のコンテナログはActionsのログで確認する。

- `metrics.json.gz`: k6の標準JSON Lines出力。Metric/Pointレコードのタグ `case_id`、`phase`（warmup/measurement）、`scenario` で各ケース・フェーズを識別する。
- `metadata.json`: 計測側/API/DBのSHA、フィクスチャSHA256、対象・設定、実際のk6バージョンとイメージID・RepoDigest、稼働したAPI/DBのイメージID、Runner・Docker情報、run ID・attemptを記録する。
- `build.log`: API/DBのビルドログ。DBのFROMはタグ指定であり、解決済みベースイメージのdigestが出力された場合は比較に利用できる。

## 比較・分析

同じ計測側SHA・ケース・設定・DB SHA・k6 digestを使用し、`phase=measurement` のサンプルをケース別に集計する。時系列の生データを分析し、実行件数・HTTPの失敗・Dropped iterationsを確認する。失敗・未完了の成果物は通常の性能比較に使わない。過去のPython版の計測とはファイル形式・シナリオ名・実行方式が異なるため、比較する場合は改めて同じ計測側SHAで測り直す。

| 指標 | k6メトリクス |
| --- | --- |
| HTTP応答時間（ms、中央値・p95・p99等） | http_req_duration（送信・待機・受信。接続確立等は含まない） |
| 最初の応答バイトまでの待機時間 | http_req_waiting |
| リクエスト数・処理率 | http_reqs、時系列 |
| 失敗・計測の成立 | http_req_failed、checks、dropped_iterations、iterations |
| iteration全体の時間 | iteration_duration |
| 送受信バイト | data_sent、data_received |

集計・比較はWorkflow外で行う。p99は1ケース約300件では少数の遅い応答に左右されるため参考値とする。Runnerの実性能、Dockerイメージの再ビルド、DBベースイメージ、キャッシュ状態の完全一致は保証されない。差が疑わしい場合は同一条件で複数回計測する。
