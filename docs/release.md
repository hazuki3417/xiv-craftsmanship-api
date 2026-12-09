# リリース手順

1. developの最新状態でPrepare Releaseを実行し、vMAJOR.MINOR.PATCHを指定。
2. 作成されたdevelop→main PRの検証済みSHAを確認し、merge commitでマージする。headが変わった場合は再準備。
3. mainからReleaseを同じversionで実行する（main HEADへの同形式タグpushも可）。初回はworkflowがdefault branchに存在する必要があるため、初回昇格PRは手動作成・検証する。
4. GitHub ReleaseのソースSHA・GHCR Digest・バージョンタグを確認する。AWSデプロイは別操作。

## 再実行

main HEADと対象SHAが同一で、既存Git Tag・Release・SHA/バージョンタグのDigestとOCI revision/sourceが一致する場合のみ再開可能。不一致、古いmain、より新しい正式Releaseが存在する場合は停止する。既存タグやReleaseを上書きしない。バージョンタグ公開後にRelease作成が失敗した場合、同じSHAタグのDigestを再利用する。Release作成成功後にlatest更新が失敗した場合、同じversionで再実行する。外部からの同時タグ変更は禁止（GHCRには原子的なcreate-if-absentの保証がない）。develop公開は手動、main pushでは公開しない。SHAタグが既に存在する場合は再ビルドせず再利用する。

実行権限・GHCR権限・実際の公開・再開は初回リリース時に検証する。
