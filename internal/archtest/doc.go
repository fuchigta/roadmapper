// Package archtest は、リポジトリ全体の Go ソースを静的に調べて設計上の不変条件
// (外部ランタイム依存ゼロ・embed FS のパスは path で組む・web/ のアセットは web.FS 経由)
// を検査するテストだけを持つ。本番コードからは import しない。
package archtest
