# API性能計測

Refs #54. APIの実装変更前後のHTTP性能を比較するため、k6で固定ケースを計測する。[API Contract Test](../api-contract/README.md) は別に実行し、39ケースの入出力仕様・異常系を検証する。計測時はWebや本番環境に接続しない。

## GitHub Actions

利用者は `CI / API Performance Measurement` を手動実行する。原則developから起動し、計測スクリプトの変更時は作業ブランチから起動する。新規Workflowはデフォルトブランチへの反映後に手動実行できる。

| 入力 | 内容 |
| --- | --- |
| target | all（既定）、search、recipe |
| api_commit | 評価対象APIの完全な40桁の小文字コミットSHA。未指定時はWorkflow起動時のSHA |

計測方法にはWorkflow起動時のソースを使用する。評価対象APIは別にチェックアウトし、そのDockerfileからローカルでビルドする。公開済みAPIイメージは使わない。DBは [baseline.json](../api-contract/baseline.json) の固定SHAを取得し、同じ [Compose](../api-contract/compose.yaml) でDB・API・k6を実行する。k6のタグを別に定義しない。過去の対象APIが現在の固定データや起動方法と互換性を持たない場合、別のコミットへ切り替えずに失敗とする。

## 計測条件

[config.json](config.json) にケースIDと負荷条件を定義し、[API Contract Testの期待応答](../api-contract/fixtures/responses.json) を参照する。計測順は固定し、ケースを並列実行しない。

| 対象 | ケースID | 入力・観点 |
| --- | --- | --- |
| search | C04 | 存在しない名称（0件） |
| search | C05 | メープル材（1件） |
| search | C06 | レザー（50件、hasMore=true） |
| recipe | R01 | メープル材（末端素材のみ） |
| recipe | R04-iron | アイアンプレート（複数候補） |
| recipe | R03-chair | フライング・チェアー（3階層・複数候補） |

各ケースの計測前に、HTTPステータス・Content-Type・JSONがレビュー済みの期待応答と一致することを確認する。負荷計測中のリクエストは1 iterationあたりHTTP GET 1回とし、期待ステータスだけを確認する。リダイレクトは追わない。計測中にレスポンス本文の再解析は行わないが、HTTPレスポンスの受信は行われる。

- constant-arrival-rate、5 requests/s、固定20 VU枠（同時に20リクエストを発行する設定ではない）
- ウォームアップ15秒（75件）、本計測60秒（300件）、タイムアウト10秒
- ウォームアップの終了猶予10秒を確保してから計測区間を開始する。2区間のVUは別で、TCP接続が引き継がれることは保証しない。DB/APIは再起動せず、ウォームアップのリクエストは計測区間の集計に含めない
- allでは計測区間1,800件。起動・事前検証・終了猶予を除くウォームアップと計測は合計7分30秒

初期値は実利用者数やSLOから決めた値ではない。固定された代表ケースの低負荷で比較するものであり、限界性能・本番の応答時間・最も重いレシピを保証しない。CPU・メモリの継続計測、pprof、EXPLAIN、ストレステスト、性能値によるQuality Gateは対象外とする。

## ローカル

Linux/macOSのDocker Compose v2、Python 3.11以上、Gitが必要。計測側・評価対象API・固定DBはクリーンなチェックアウトを使用する（計測側と対象APIは同じでもよい）。評価対象の追加ビルド要件はそのDockerfileに従う。DBはbaseline.json記載のSHAをチェックアウトする。

リポジトリルートから実行する例（出力先はすべてのチェックアウトの外に作成し、未作成のディレクトリを指定する）。

```bash
python3 -B tests/api-performance/run.py \
  --api-source /absolute/path/to/api-under-test \
  --fixture-db /absolute/path/to/fixed-db \
  --target all \
  --project api-performance-local-001 \
  --output /absolute/path/to/new-measurement-results
```

必要なら `--api-commit <完全SHA>` も指定して評価対象を照合する。プロジェクト名は実行ごとに変える。同名のコンテナ・ネットワーク・ボリュームが存在する場合は実行しない。コンテナ起動後は、成功・失敗時にログ収集（失敗時）とボリューム削除を行う。強制終了・Runner消失時は後片付けが完了しない場合があるため、ローカルでは該当のプロジェクトだけを確認・削除する。Dockerの接続先はローカルの隔離された開発用環境を使用する。

## 成果物と確認方法

成功時は `measure-api-performance` が3日間保存される。失敗・キャンセル時は、取得済みデータと診断ログを `measure-api-performance-failed` として可能な範囲で保存する。キャンセルや強制終了時の保存は保証されない。失敗成果物は有効な比較データとして扱わない。

- `raw/<case-id>.json.gz`: k6のMetric/Pointレコード（JSON Lines）。`case_id`、`phase`（preflight/warmup/measurement）、本計測・ウォームアップでは `scenario` で識別する。
- `metadata.json`: 計測側/API/DBのSHA、期待応答ファイルのSHA256、設定とケース、k6バージョン・イメージIDとRepoDigest、API/DBイメージID、DockerfileのFROM参照とビルドログで取得できた解決済みFROM参照、Runner・Docker情報、実行日時・状態を記録する。
- `diagnostics/`: ローカル・失敗成果物で起動、ビルド、k6のログ、後片付けの結果を確認する。

手動で取得した成功成果物を展開後、同じ計測コミットで確認する。

```bash
python3 -B tests/api-performance/verify.py /absolute/path/to/extracted-artifact
```

計測の成功は、事前検証成功、各ケースのwarmup/measurement完了、期待HTTPステータス・件数、通信失敗なし、dropped_iterationsなし、必要な生データとメタデータの存在、後片付け成功で決まる。k6がゼロ件のdropped_iterationsを記録しない場合は、他の件数検証を満たしていれば0件とする。レスポンス時間の合否閾値は設定しない。この検証は計測完了条件の確認であり、集計・性能比較ではない。

比較時は同じ計測側SHA・ケース・設定・DB SHA・k6 digestを使用し、`phase=measurement` のサンプルだけを集計する。

| 指標 | k6メトリクス |
| --- | --- |
| HTTP応答時間（ms、中央値・p95・p99等） | http_req_duration（送信・待機・受信。接続確立等は含まない） |
| 最初の応答バイトまでの待機時間 | http_req_waiting |
| リクエスト数・実際の処理率 | http_reqs、時系列 |
| 失敗・計測の成立 | http_req_failed、checks、dropped_iterations、iterations |
| iteration全体の時間 | iteration_duration |
| 送受信バイト | data_sent、data_received |

取得した生データの集計・比較はWorkflow外で行う。p99は1ケース300件では少数の遅い応答に左右されるため参考値とする。Runnerの実性能、Dockerイメージの再ビルド、DBのFROMがタグで指定されていることによるベースイメージ差、キャッシュ状態の完全一致は保証されない。DB/API/k6のイメージ情報を比較し、ベースの解決済みdigestがビルドログにない場合は同一と断定しない。差が疑わしい場合は同一条件で複数回計測する。

## 計測ツールの回帰テスト

```bash
python3 -B -m unittest discover -s tests/api-performance -p 'test_*.py'
node --input-type=module --check < tests/api-performance/measure.js
```

実コンテナを起動しない検証であり、PRの既存Release Workflow Validationでも実行される。手動Workflowの実計測は別途確認する。
