# CIの品質検証

develop・main向けのPull Requestでは、変更ファイルにかかわらずQuality Gateを起動する。既存の個別検査を並列に実行するため、変更パスの判定処理は設けない。CodeQLは既存の独立Workflowで実行する。

| 検査 | PR | 手動Quality Gate / リリース時の呼び出し |
| --- | --- | --- |
| API Validation（Goの依存関係、テスト、ビルド、Dockerイメージ） | 実行 | 実行 |
| Dataset Integration（固定DB・Webデータ） | 実行 | 実行 |
| OpenAPI Generation（仕様と生成モデル） | 実行 | 実行 |
| API Contract（固定DBを使うHTTP回帰検査） | 実行 | 実行 |
| GHCR非公開ビルド（Buildx、push:false） | 実行 | 対象外 |
| Release Workflow Validation（全Workflowの構文、リリース用スクリプト、Dependabot判定の回帰テスト、k6スクリプトの構文） | 実行 | 対象外 |

`Quality Gate Result` は、必要な検査がすべてsuccessとなった場合のみ成功する。failure・cancelled・予期しないskipped・結果の欠落は不合格とする。PR以外で意図的に実行しない2検査についてのみskippedを期待する。PRの新しいコミットでは古いQuality Gateの実行がキャンセルされる。手動・リリースの実行はPRのキャンセル対象としない。

各4検査とRelease Workflow Validationは個別にworkflow_dispatchで実行できる。部分検証をPRのQuality Gateの代わりにしない。

`Automation / OpenAPI Code Generation` は生成モデルの更新を依頼するためのワークフローであり、品質検証とは分けて実行する。生成ジョブは読み取り権限で `make inspect` と `make gen` を実行し、書き込み権限を持つ別ジョブは生成モデルだけを承認用PRへ反映する。既存の `CI / OpenAPI Generation` ではコミット済みモデルと再生成結果の一致を引き続き検証する。依頼方法は [README](../README.md#actionsでモデルを再生成する) を参照する。

Prepare Release・Release・手動のdevelopイメージ公開（CI / GHCR Images）は、従来どおり4検査をすべて通過してから後続処理を実行する。PRではGHCRへ公開しない。詳細なリリース手順は [release.md](release.md) を参照する。

各検査の実装・テスト用リポジトリの固定SHAは変更しない。CodeQLを含む必須ステータスチェックの登録およびDependabot自動マージの有効化は、実PRの検査結果を確認した後の別作業とする。

Dependabotの自動マージ条件と導入手順は [dependabot-auto-merge.md](dependabot-auto-merge.md) を参照する。

## ワークフローの追加方針

一時的な動作確認や検証のみを目的とする GitHub Actions ワークフローの新設を禁止する。検証後に削除する前提の場合や、作業ブランチ内だけで使用する場合も対象とする。ワークフローを削除しても Actions タブの一覧に登録情報が残る場合があるため、短期の検証のために不要なワークフローを登録しない。

- 検証にはローカル実行、既存の CI・手動実行ワークフロー、作業ブランチ上のテストコードを利用する。
- ワークフロー自体を変更する場合は、変更対象のワークフローの実行結果を確認する。
- 継続的な CI/CD・運用に必要なワークフローを新設する場合は、目的と既存のワークフローで代替できない理由を提示し、事前に承認を得る。

## API性能計測・性能テスト

利用者は `CI / API Performance Measurement` を手動実行する。`mode=measure`（既定）で性能計測、`mode=test` で本計測のケース別p95の応答時間閾値をk6のThresholdsで判定する。計測方法は起動時のコミット、評価対象APIは入力した完全SHAに固定する。DBはAPI Contract Testと同じ固定リビジョン、k6は同じComposeのイメージタグを使用する。k6を1回実行し、シナリオ別に計測する。k6の生データ（JSON Lines/gzip）、標準Web DashboardのHTMLレポート、メタデータ、ビルドログは3日間保存される。

PR・リリースの品質検証には計測実行や性能値の合否判定を追加しない。Release Workflow Validationではk6スクリプトとメタデータ収集スクリプトの構文を検査する（コンテナを起動しない）。GitHub-hosted Runnerはジョブ終了後に破棄されるため、性能計測Workflowではコンテナやイメージを明示的に削除しない。計測方法・負荷条件・ローカル手順は [API性能計測ガイド](../tests/api-performance/README.md) を参照する。
