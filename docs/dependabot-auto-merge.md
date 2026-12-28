# Dependabotの条件付き自動マージ

[GitHub公式の自動化手順](https://docs.github.com/ja/code-security/tutorials/secure-your-dependencies/automate-dependabot-with-actions)に従い、公式Action `dependabot/fetch-metadata` で更新内容を取得する。条件を満たすPRにGitHub標準のAuto-mergeを設定し、必須チェックの完了待ちとマージはGitHubに任せる。リリースとデプロイは既存の手動運用を維持する。

## 対象

develop向け、同一リポジトリ、Dependabot作成、draftでないPRを対象とする。

| エコシステム | 自動マージ候補 | 手動マージ対象 |
| --- | --- | --- |
| Go | 1.0.0以上の安定版Patch・Minor | Major、0.x、擬似バージョン、プレリリース |
| GitHub Actions | 1.0.0以上の安定版Patch・Minor | Major、0.x、プレリリース、自動マージ判定自体の更新 |
| Docker | なし | すべての更新 |
| Docker Compose | `grafana/k6` の1.0.0以上の安定版Patch・Minor | Major、0.x、プレリリース、k6以外の更新 |

共通して、直接依存（productionまたはdevelopment）、既知の更新前後のバージョン、メンテナー変更指標なし、同一メジャーでのバージョン増加、単一エコシステムのPRに限定する。グループ内の全依存関係と全変更ファイルが条件を満たす必要がある。間接依存、判定不能、ダウングレード、その他のファイル変更は手動マージとする。セキュリティ更新も同じ条件で判定し、検査は省略しない。メンテナー変更指標はパッケージ所有者の独立した監査ではない。

- Go: ルートの `go.mod` と、必要に応じて `go.sum` の修正だけを許可する。ベースとHEADの `go.mod` を取得し、メタデータに一致する既存の直接依存のバージョンだけを置き換えた内容がHEADおよびPRの差分と一致することを確認する。モジュール名、追加・削除、間接依存、`go`、`toolchain`、`module`、`replace`、`exclude`、`retract`、その他の行を変更すると対象外になる。特殊な書式などでバージョンを特定できない場合も手動とする。公式メタデータと実際のバージョンで `v` の有無が異なる場合は比較時に揃える。既存の `go.sum` 内のチェックサム変更はすべてを独自監査せず、Go依存の検査とCIに委ねる。ベース更新との競合でファイル内容を照合できない場合はDependabotにrebaseを依頼する。
- GitHub Actions: WorkflowやComposite Action内の `uses:` のAction名を維持した完全なSHAの更新に限定する。新しいActionの追加、設定、入力、権限の変更は手動とする。判定に使う `dependabot/fetch-metadata` と `dependabot-policy.yml` 自身の更新は手動とし、更新された判定Actionの実行前に除外する。
- Docker: ベースイメージの変更は引き続き手動マージとする。
- Docker Compose: リポジトリルートの `grafana/k6` の単一依存更新に限定する。`compose.tasks.yaml` の既存 `k6` サービスの `image: grafana/k6:<version>` の数値タグだけをメタデータに従って置き換えた内容がHEADおよびPR差分と一致することを確認する。ファイル追加・削除・改名、他の設定やイメージの変更、複数依存、タグ以外の変更、判定不能な場合は手動マージとする。

既存のQuality Gate（Go、固定データによる結合検査、API契約、OpenAPI、コンテナビルド、Workflow検証）とCodeQLで検査する。OSS内部の安全性や本番環境の全互換性を保証するものではない。リリース・デプロイの起動条件は変更しない。

## グループ設定

| エコシステム | グループ | 更新内容 |
| --- | --- | --- |
| Go | `go-pre-v1` | 現在0.x系のモジュール（擬似バージョンを含む） |
| Go | `go-compatible` | Patch・Minor（`go-pre-v1` に該当しない更新） |
| Go | `go-review` | 上記以外 |
| GitHub Actions | `github-actions-compatible` | Patch・Minor（`dependabot/fetch-metadata` を除く） |
| GitHub Actions | `github-actions-review` | 上記以外 |
| Docker | `docker-images` | 既存のイメージ更新グループ |
| Docker Compose | グループ化しない | `grafana/k6` のみ（`allow` で限定） |

複数グループに一致する更新は先に定義されたグループへ割り当てられるため、`go-pre-v1` を `go-compatible` より先に、`go-review` を最後に定義する。Dependabotのグループは現在のバージョンを条件に指定できないため、`go.mod` の0.x系（直接依存・間接依存・擬似バージョン）のモジュール名を列挙する。依存関係の追加や1.0.0以上への移行時はこの一覧を見直す。compatibleに0.xや間接依存等が混じる場合も、従来の判定によりPR全体が手動マージになる。各グループの `applies-to: version-updates` は通常のバージョン更新のみを対象とする。セキュリティ更新設定は変更しない。

Go Modulesは平日（月〜金）の09:00に更新を確認する。GitHub Actionsは毎週月曜日の09:30、Dockerは10:30、Docker Composeは10:45に更新を確認する。時刻は日本時間とする。スケジュールはエコシステム単位で設定されるため、Goの手動レビュー対象も平日に確認される。各エコシステムのPR上限は5件とする。更新確認の開始時刻やグループの処理順序は保証されない。グループ変更後に既存PRが閉じられたり再作成されたりする場合がある。競合時は `@dependabot rebase` で更新を依頼する。

参考: [Dependabotの設定オプション](https://docs.github.com/en/code-security/dependabot/working-with-dependabot/dependabot-options-reference)。

## メタデータ・権限と実行条件

[fetch-metadata v3.1.0](https://github.com/dependabot/fetch-metadata/blob/v3.1.0/action.yml) を完全なSHA `25dd0e34f4fe68f24cc83900b1fe3fe149efef98` で固定し、`updated-dependencies-json` の全項目を判定する。集約されたupdate-typeだけは使用せず、コミット検証も無効化しない。

Workflowは `pull_request` で実行し、PRにチェックを紐づける。PR APIの全ページを取得して変更ファイル数を照合し、判定コードは不変のベースコミットSHAから取得する。Goまたはk6のDocker Composeの場合はベース・HEADのSHAで対象ファイルを取得してデータとして扱う。書き込み権限を持つジョブではPRのコードをcheckout・実行しない。GITHUB_TOKENの `contents: write` と `pull-requests: write` はこのジョブに限定する。自動承認、PAT、独自commit statusは使用しない。

通常PRのPolicyチェックは処理なしで成功する。対象外のDependabot PRも判定が正常に完了すれば手動マージできる。メタデータ取得失敗、空のJSON、HEAD不一致、ファイル取得失敗ではチェックが失敗する。自動マージの有効化後は、必要なRulesetsが存在し、現在のHEADが一致する場合だけGitHubの `gh pr merge --auto --merge --match-head-commit` を使用する。対象外・判定失敗の場合は既存のAuto-merge設定を解除する。解除に失敗した場合は手動で確認する。

参考: [Dependabot起点のActionsの権限と制約](https://docs.github.com/en/code-security/reference/supply-chain-security/dependabot-on-actions)。

## 回帰テスト

Bashとjqが利用できる環境で `bash scripts/ci/test-dependabot-policy.sh` を実行する。対象・対象外のバージョン、グループ、ファイル・差分の条件を検証する。PRではQuality Gate配下のRelease Workflow Validationで同じテストが実行される。リリース時のQuality Gateの検査範囲は変更しない。

## 段階的な導入

1. この変更をdevelopへ手動でマージする。変数 `DEPENDABOT_AUTO_MERGE_ENABLED` は未設定またはfalse、Allow auto-mergeは無効のままとする。
2. develop向けの既存RulesetをActiveにしたまま、PR必須、承認数0、最新ベース必須、下記の必須チェックを登録する。既存の削除・force-push禁止を維持し、Bypassを追加しない。mainは変更しない。
3. Dependabotの更新確認を実行し、対象のGo・Actions・k6更新と対象外の更新が想定どおり判定されることを実PRまたは回帰テストで確認する。この時点ではAuto-mergeは設定されない。
4. 必須チェックの失敗・キャンセル時にマージが禁止され、新HEADに対して必須チェックが必要になることを確認する。チェックの発行元、Rulesetsの実効設定を確認する。
5. Allow auto-mergeを有効化し、既存のmerge commit方式を維持する。Actionsの変数 `DEPENDABOT_AUTO_MERGE_ENABLED=true` を設定する。実PRでGitHub APIの書き込み権限と必須チェック成功後のマージを確認する。403が発生した場合は変数をfalseに戻し構成を再検討する。

| 必須チェック | 発行元 |
| --- | --- |
| Quality Gate Result | GitHub Actions |
| Analyze Go on Linux | GitHub Actions（CodeQL） |
| Dependabot Auto-merge Policy | GitHub Actions |

Quality GateとCodeQLは既存のPRの実行結果で名前を確認済み。Policyを含む3チェックの発行元は登録前にGitHub UIで確認する。実効Rulesetsの取得APIでもPR必須、strict required checks、3チェックの存在を確認する。APIによる確認はBypassや発行元の監査を代替しない。

参考: [Rulesetsの作成](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-rulesets/creating-rulesets-for-a-repository)、[Auto-merge設定](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/configuring-pull-request-merges/managing-auto-merge-for-pull-requests-in-your-repository)、[gh pr merge](https://cli.github.com/manual/gh_pr_merge)。

Docker Composeの設定追加後はDependabotの更新確認の結果を確認する。k6の更新がない場合は、次回以降の実PRで公式メタデータ（`packageEcosystem: docker_compose`、ディレクトリ、依存名、更新前後のバージョン）と自動マージ判定を確認する。判定不能なPRでは自動マージを有効にしない。

## 停止・例外対応

- 変数をfalseにし、必要に応じAllow auto-mergeを無効にする。変数だけでは既存の予約は解除されないため、設定済みのPRはGitHub UIで個別に解除する。
- メタデータ不足、権限エラー、Rulesets欠落はログを確認し、原因を修正した後で再実行する。必須チェックやコミット検証は無効化しない。
- HEADの照合は設定時点で行われるため、その後のPR更新を恒久的に固定するものではない。新HEADの必須チェックと最新ベース条件を実環境で確認する。PR更新と解除の間には競合の余地があるため、未検証の状態で有効化しない。
