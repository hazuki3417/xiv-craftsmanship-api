# Goバックエンドのアーキテクチャ

## 位置づけ
Issue #12で合意した初期設計基準。xiv-craftsmanship-apiで実装・検証し、memoria-apiへの適用時の参考とする。共通ライブラリの開発や他リポジトリの変更は対象外。一般性、Goの慣習、ドメイン表現、テスト容易性、保守性、拡張性、シンプルさを均衡させる。memoria-designは参考情報であり正本として流用しない。

## 責務と依存規則
- Presentation: HTTP等の入力、プロトコル検証、Application呼び出し、DTO・公開エラー変換。
- Application: UseCaseの処理順序、認可、外部I/Oの協調、整合性境界、実行制限。
- Domain: 技術非依存の概念、ルール、不変条件。通常のstructと関数を基本とし、必要に応じて振る舞い・専用型を追加する。DDDの戦術パターンを強制しない。
- Infrastructure: PostgreSQL等の外部I/O、永続化型の変換、技術固有エラーの分類。
- Bootstrap: 設定・リソース・依存関係の組み立てと終了責任。処理レイヤーから参照しない。

ソース依存はPresentation→Application/Domain、Application→Domain、Infrastructure→内側のPort/Domain。内側はHTTP・DB・生成型・外部SDKの具体実装を知らない。Portは利用側が必要な操作を定義し、独立パッケージを必須としない。実行時の呼び出し方向とimport方向を区別する。

## 実装規則
- レイヤーを基本に責務・機能・技術で分割。ファイル数だけでpackageを分割しない。空packageを作らない。
- 関連するUseCaseはServiceにまとめ、依存・責務が独立するとき分割。UseCaseとApplication Serviceを別の必須層にしない。
- 手動Constructor Injection。必要な依存だけを渡す。Container/Factoryは実際の生成・管理責務がある場合のみ利用する。
- DB型と生成モデルは境界に閉じ込める。DomainとApplication Outputは意味が異なる場合に分ける。同じstructを機械的に増やさない。
- Go標準error、errors.Is/As、wrappingを利用し、外部契約の変換はPresentation。ログは適切な境界で記録。
- 短い小文字package名、意味のあるファイル名、ID等のGoの略語慣習、gofmt。context.ContextはI/O関数の先頭引数。
- Transaction境界はApplicationが決め、具体実装はInfrastructure。複数Repositoryや非同期処理の詳細は必要時に設計し、本APIに不要な機能を実装しない。
- 生成モデルはinternal/presentation/openapi/model_*.goのみ。生成コマンドで管理し手動編集しない。

## テストと移行
標準testingと手書きStub/Fakeを基本に、Domainの純粋なルール、Applicationの異常系、PresentationのHTTP変換、実DBのSQLを独立して検証する。固定k6は外部契約の回帰検証であり、内部テストの代替ではない。既存テストの機械的なimport/constructor追従は許容するが、期待値・ケース・skip条件を弱めない。

固定基準: develop 23ef26e68b71be5287271f4dc486408159185dee。tests/api-contract/、api-contract.yml、OpenAPI契約、固定DB/Webリビジョン、期待値・実行条件は変更禁止。SQL・検索順位・再帰展開・制限・エラー・起動挙動は維持する。

## 現在の構成
- main.go: 実行入口
- internal/bootstrap: 手動DIと終了処理
- internal/config: 環境設定
- internal/observability: Logger
- internal/domain: DB非依存のモデルと純粋な検証
- internal/application: Service、検索、再帰展開、Port、Output、エラー
- internal/infrastructure/postgres: SQL、接続、DB型とモデルの変換、技術エラー分類
- internal/presentation/openapi: HTTPアダプターと生成モデル。旧生成由来のルーター等は既存挙動を維持し、モデルのみ再生成対象とする。

単一プロセスなのでルートmainを維持。検索・レシピ取得は同一製作ドメインのServiceにまとめる。DB行は同じフィールド構造を持つ別型から明示変換する。Application OutputのJSONタグは既存の変換検証に必要なため維持する。DB障害分類はPostgreSQL境界、ContextキャンセルはPresentationでも分類する。起動時の異常終了や /openapi.yaml の既存挙動は変更しない。Dataset Integrationの対象パスと生成モデルの配置先のみ機械的に変更し、固定k6は不変。

設計の初期基準と実装済み状態は区別し、重要な課題はIssue #12に記録する。固定k6、Dataset Integration、Go Test/Vet/Build、OpenAPI Generation、Docker/GHCR buildを各コード変更PRで確認する。マージ・公開は明示承認を要する。

## 品質管理
- API Validationでgo mod tidyの差分がないことを検査し、不要な依存や未反映の依存変更を検知する。
- internal/architecture_test.goで本番コードの直接importを検査する。Domain/Applicationは外部モジュールおよびdatabase、net、os、syscall、unsafe、plugin系を禁止し、内部レイヤーの許可方向も検査する。テスト用import、標準ライブラリの推移依存、実行時の副作用までは保証しない。必要な例外は理由と検証を記録する。
- フォーマットの最終整理はユーザーが担当するため、今回の自動修正対象外とする。
- OpenAPI Generatorのignoreは生成先の相対パスであり、リポジトリ内のPresentationのパスとは異なる。モデルのみを一時ディレクトリからコピーする。
- GHCRのPR検証から廃止済みgo/、handlefunc/のパスを除去する。公開条件、ECRのトリガー、固定k6の実行条件は変更しない。

## レシピAPIの素材配列順
GET /recipe/{recipeId} は全階層・全候補レシピの materials を、同一親レシピ単位でクリスタル、中間素材、末端素材の順に返す。同一分類内では itemName、同名の場合は itemId の昇順とし、Go標準の文字列比較を使用する。Applicationで素材構築後、キャッシュ格納前にソートする。候補レシピの順序、数量、構成、整合性検証は変更しない。
