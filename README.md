# XIV Craftsmanship API

FFXIVの製作品検索と再帰的なレシピ情報を提供する参照専用REST APIです。API v2の契約は[Web側のOpenAPI](https://github.com/hazuki3417/xiv-craftsmanship-web/blob/develop/schemas/openapi.json)に従います。カンパニー製作は拡張領域とし、ジョブによって検索・レシピ取得の対象から除外します。DBのIDは維持します。

## アーキテクチャ

[設計・実装方針](docs/architecture.md)を参照してください。

## ローカル開発環境

Devboxでは `go@1.27` を使用し、実行するパッチバージョンを `devbox.lock` に固定します。`GOTOOLCHAIN=local` により、Devboxで選択されたGo以外のtoolchainをGoコマンドから自動ダウンロードしません。現在のGoバージョンはDevbox環境で1.27.4、CI・Dockerで1.27.5です。パッケージが更新された場合は `devbox update` でロックを再生成し、`devbox run -- go version`、`devbox run -- go test ./...` で確認します。

API・DB・Jaegerの起動、使用するイメージの選択、Webとの接続は[ローカル開発環境の手順](docs/local-development.md)を参照してください。

## トレース計測

[OpenTelemetryによるローカル計測](docs/observability.md)を参照してください。ローカルComposeのAPIでは計測を有効にし、Compose外で直接起動するAPIでは既定で計測しません。

## 検索・レシピ取得

- 検索語の前後の空白を除去し、SQLのワイルドカード文字はリテラルとして扱います。完全一致・前方一致・その他の一致の順に優先し、最大51件取得して先頭50件を返します。
- PostgreSQLのC照合順序を使用します。大小文字を区別し、名称順はUTF-8のバイト順（五十音順ではない）とします。ジョブ順は8製作職の順序に従い、革細工師と皮細工師は同順位とします。
- レシピ候補はrecipeId昇順とします。レシピ固有の材料参照関係を再帰展開します。材料なしのレシピは正常です。候補欠落・属性不整合・循環はエラーとし、末端素材へ読み替えません。
- 候補間の分類属性の矛盾、候補IDの重複、深さ50超、展開後のレシピ・材料ノード数10,000超（キャッシュ済みの枝の再出現も含む）は拒否します。防御的な制限であり、変更前に実際の失敗原因を調査します。境界値は人工fixtureと代表的な実レシピで検証します。

## テスト・CI

API ValidationではGo Test・Vet・Buildに加え、go mod tidy後のgo.mod/go.sumに差分がないことを確認します。

分類スキーマと最終処理済みseedを持つxiv-craftsmanship-dbを使用します。

```sh
go test ./...
TEST_DATABASE=1 go test ./...
```

後者は初期化済みPostgreSQLを使用するリポジトリ結合テストも実行します。

CI / Dataset Integrationは固定したDB・Webのリビジョンを取得し、コミット済みseedからDBを構築し、OpenAPI文書を比較し、HTTPハンドラー経由で検索・再帰レシピ応答を検証します。代表データの検証であり、全カタログの監査やデプロイは行いません。

## データの正本と検証方針

ゲームデータの正本はスクレイピング元とします。テストを通す目的で元データの値を手動で書き換えません。抽出・変換・DB制約・派生属性・API契約の整合性を検証し、元データの全レシピを保証することは目的としません。通常の結合テストは代表的な実レシピを使い、正常系・異常系・境界値は単体テストで検証します。手動実行を含め、全カタログの再帰監査は不要です。

問題発生時は該当レシピで再現し、取得元・スクレイピング結果・DB取込と最終処理・API出力・Web側の利用を比較して、責任のある層で原因を修正します。取得元自体に矛盾がある場合は根拠を記録し、対象リクエストを明示的に処理します。推測によるデータ補正や不完全なBOMの正常返却は行いません。

## OpenAPIモデル生成

OpenAPIのJSON文書はroot.yamlに格納します（JSONは有効なYAML）。タグでGoのコントローラーを分類します。通信モデルを生成し、サービスで検証済みドメインデータを通信モデルへ変換します。

Generatorのバージョンは7.12.0に固定します。

| コマンド | 内容 |
| --- | --- |
| `make inspect` | 仕様の検証 |
| `make gen-preview` | 独立した一時ディレクトリで2回生成し、結果を比較・出力 |
| `make gen` | 生成成功後にinternal/presentation/openapi/model_*.goのみを置換 |
| `make gen-check` | コミット済みモデルと新規生成結果を比較 |

手書きのサービス・コントローラー・ドメインコードは上書きしません。CIでは2回の再生成、コミット済みモデルとの比較、手書きサービスの変換処理のテストを行います。送信JSONには生成された必須フィールド検証ヘルパーを使用せず、falseの真偽値・空配列を含む意味上の妥当性をドメインで検証します。

### Actionsでモデルを再生成する

1. 作業ブランチにOpenAPI仕様の変更をコミットする。
2. [常設の生成依頼Issue #47](https://github.com/hazuki3417/xiv-craftsmanship-api/issues/47) に `/openapi generate feature/example`（ブランチ名は対象に置き換える）とコメントする。Owner・Member・Collaboratorの新規コメントが対象となる。Actionsの `Automation / OpenAPI Code Generation` をdevelopから手動実行し、`target_branch` を指定してもよい。
3. 生成された `internal/presentation/openapi/model_*.go` の追加・変更・削除だけを含むPRが作業ブランチ向けに作成される。差分がない場合はPRが作成されない。
4. 生成元のコミットと差分を確認し、承認用PRを手動でマージする。その後、作業ブランチからdevelopへの通常PRで既存のQuality Gateを確認する。

対象は作業ブランチに限定する。develop、main、生成候補ブランチは指定できない。生成中に対象ブランチが更新された場合は再依頼する。既存の承認用PRがある場合はレビューし、不要なら閉じてから再依頼する。候補ブランチの強制更新・対象ブランチへの直接push・自動承認・自動マージは行わない。

ActionsからPRを作成するため、リポジトリのSettings → Actions → Generalで `Allow GitHub Actions to create and approve pull requests` を許可する必要がある。このワークフローではPRを作成するためだけに使用し、承認は行わない。

## ブランチ運用

- developをデフォルト・開発基準とし、作業ブランチと通常PRはdevelopを基準とします。
- mainはリリース用とし、developからmainへのPRでリリースします。
- 対象CIの成功と明示的な承認を確認してマージします。
- マージ済み作業ブランチは原則削除します。
- コンテナイメージの公開先はGHCRに統一します。

## API実行イメージ

開発・結合テスト・本番は共通のDockerfileを使用します。GoバイナリはCGO無効、trimpath、デバッグシンボル除去で構築し、Alpineの最終ステージへ実行ファイルのみを配置します。実行ユーザーは非root (UID/GID 65532)、環境設定は従来どおり起動時に注入します。wgetによる8080/health確認は維持します。

```sh
docker build -f docker/xiv-craftsmanship-api/Dockerfile -t xiv-craftsmanship-api:local .
```

.dockerignoreはGoビルドに必要なファイルだけを許可し、.env、Git履歴、テストfixture等を除外します。Goは1.27系を使用し、必要な最低バージョンとCIで使用するtoolchainをgo.modに記載します。Dockerのビルド環境はGo 1.27系、RuntimeはAlpine 3.25を使用し、ベースイメージは検証済みDigestで固定します。CIでビルド・サイズ・非root実行・linux/amd64を確認します。CI Runnerと本番EC2は同じアーキテクチャを使用し、マルチアーキテクチャビルドは採用しません。Digest更新はDependabot等のPRと既存CIで検証します。既存API契約の期待値と固定DB fixtureは変更しません。

## GHCRイメージ公開

mainへのpush、またはdevelop/mainからの手動実行で、API Validation・Dataset Integration・OpenAPI Generation・API Contractの成功後にGHCRへ公開します。PRではビルド検証のみ行います。

コミットSHAタグと、develop（最後に公開した開発用イメージ）またはlatest（main）を付与します。再実行によりSHAタグが更新されることがあります。3層結合テストではタグを直接指定し（既定develop、必要に応じてSHAタグ）、実際に起動したImage IDとRepoDigestsをSmoke Testで記録します。digestの事前解決は行いません。パッケージの可視性・参照権限はGHCRで管理します。GHCRへの公開とサービス提供環境へのデプロイは別工程です。

## 3層結合テスト

Smoke Test・ブラウザE2Eの手順は[Web側の結合テストガイド](https://github.com/hazuki3417/xiv-craftsmanship-web/blob/develop/docs/integration-testing.md)を参照してください。

開発用イメージ公開と3層Smoke・E2Eは手動実行のみとします。変更した層のイメージ公開が完了し、必要なイメージとテストコードの対応を確認してから結合テストを実行します。PR・push・イメージ公開によるE2E起動やリポジトリ間の自動実行連携は対象外です。Dataset Integrationは固定DB/Webリビジョンを検証する独立したAPI CIです。

## PRのCI発火条件

各検証CIは自身のワークフローと検証に関連するソース・データ・設定の差分があるPRでのみ実行します。Markdownのみの変更は対象外です。手動実行・GHCR公開前の再利用CIは変更パスにかかわらず実行できます。公開条件は変更しません。
