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
- 生成モデルは現行のgo/model_*.goのみ。生成コマンドで管理し手動編集しない。

## テストと移行
標準testingと手書きStub/Fakeを基本に、Domainの純粋なルール、Applicationの異常系、PresentationのHTTP変換、実DBのSQLを独立して検証する。固定k6は外部契約の回帰検証であり、内部テストの代替ではない。既存テストの機械的なimport/constructor追従は許容するが、期待値・ケース・skip条件を弱めない。

固定基準: develop 23ef26e68b71be5287271f4dc486408159185dee。tests/api-contract/、api-contract.yml、OpenAPI契約、固定DB/Webリビジョン、期待値・実行条件は変更禁止。SQL・検索順位・再帰展開・制限・エラー・起動挙動は維持する。

## 現在の移行段階
最初の変更ではBootstrapを追加し、不要なDomain/Factory/空Serviceと未使用の注入依存を除去する。HTTPアダプターが必要なUseCase interfaceを所有する。既存のgo/、internal/domain/repository、ルートmain.goはDataset Integration、生成スクリプト、Docker buildとの整合性のため維持する。DB型への依存、DBエラー分類、最終的な物理配置は次工程の対象。validatorのmodule整理はgo mod tidyによる確認ができる段階で行う。

設計の初期基準と実装済み状態は区別し、重要な課題はIssue #12に記録する。固定k6、Dataset Integration、Go Test/Vet/Build、OpenAPI Generation、Docker/GHCR buildを各コード変更PRで確認する。マージ・公開は明示承認を要する。
