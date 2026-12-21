# CIの品質検証

develop・main向けのPull Requestでは、変更ファイルにかかわらずQuality Gateを起動する。既存の個別検査を並列に実行するため、変更パスの判定処理は設けない。CodeQLは既存の独立Workflowで実行する。

| 検査 | PR | 手動Quality Gate / リリース時の呼び出し |
| --- | --- | --- |
| API Validation（Goの依存関係、テスト、ビルド、Dockerイメージ） | 実行 | 実行 |
| Dataset Integration（固定DB・Webデータ） | 実行 | 実行 |
| OpenAPI Generation（仕様と生成モデル） | 実行 | 実行 |
| API Contract（固定DBを使うHTTP回帰検査） | 実行 | 実行 |
| GHCR非公開ビルド（Buildx、push:false） | 実行 | 対象外 |
| Release Workflow Validation（全Workflowの構文、リリース用スクリプト、Dependabot判定の回帰テスト） | 実行 | 対象外 |

`Quality Gate Result` は、必要な検査がすべてsuccessとなった場合のみ成功する。failure・cancelled・予期しないskipped・結果の欠落は不合格とする。PR以外で意図的に実行しない2検査についてのみskippedを期待する。PRの新しいコミットでは古いQuality Gateの実行がキャンセルされる。手動・リリースの実行はPRのキャンセル対象としない。

各4検査とRelease Workflow Validationは個別にworkflow_dispatchで実行できる。部分検証をPRのQuality Gateの代わりにしない。

Prepare Release・Release・手動のdevelopイメージ公開（CI / GHCR Images）は、従来どおり4検査をすべて通過してから後続処理を実行する。PRではGHCRへ公開しない。詳細なリリース手順は [release.md](release.md) を参照する。

各検査の実装・テスト用リポジトリの固定SHAは変更しない。CodeQLを含む必須ステータスチェックの登録およびDependabot自動マージの有効化は、実PRの検査結果を確認した後の別作業とする。

Dependabotの自動マージ条件と導入手順は [dependabot-auto-merge.md](dependabot-auto-merge.md) を参照する。
