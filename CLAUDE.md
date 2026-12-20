# CLAUDE.md — roadmapper 開発ガイド

Go 製の学習ロードマップ静的サイトジェネレータ CLI。`roadmap.yml` + `content/*.md` から
GitHub Pages / GitLab Pages 対応の静的サイトを生成する。**外部ランタイム依存ゼロ** が最重要設計原則
(Node.js・graphviz・Python などを実行時に要求しない。ライブラリは Pure Go を優先)。
`os/exec`・cgo・`plugin` の import は `internal/archtest` が検出する (例外は `deploy.go` の任意の `diff` 表示だけ)。

規約の正はそれぞれ次にある。ここには重複させない。

- `.claude/rules/architecture.md` — シングルバイナリ原則、データフロー、レイヤー責務、フロントエンド方針
- `.claude/rules/go-conventions.md` — エラー処理、命名、embed FS の `path.Join`、`html/template`
- `.claude/rules/testing.md` — テーブル駆動・ゴールデンファイル (`UPDATE_GOLDEN=1`)・モック方針
- `.claude/skills/release/SKILL.md` — リリース手順 (タグ作成・CI 監視・リカバリ)

## コマンド

```bash
# 初回セットアップ (クローン後)
mise install              # mise.toml の spotter を導入
lefthook install

go build ./...
go test -race ./...                  # CI (test.yml) と同じ
go test ./internal/render/...        # 単一パッケージ
go vet ./... && staticcheck ./...    # lint の実体 (golangci-lint は使っていない)

go run ./cmd/roadmapper init demo --template frontend-beginner
go run ./cmd/roadmapper build -c demo/roadmap.yml -o demo/dist   # --drafts で下書きをプレビュー
go run ./cmd/roadmapper validate -c demo/roadmap.yml             # --strict で警告もエラー扱い
go run ./cmd/roadmapper dev -c demo/roadmap.yml                  # Ctrl+C で終了
```

## 品質チェック

| 検査 | 手元での実行 | 設定・CI |
|---|---|---|
| フック一式 | `lefthook run pre-commit` / `lefthook run pre-push` | `lefthook.yml` (pre-commit: vet・staticcheck・gofmt、commit-msg: Conventional Commits、pre-push: テスト + spotter 全検査) |
| ドキュメントと実装の一致 | `spotter check --range origin/master..HEAD` | `.spotter.yml`、`.github/workflows/test.yml` |
| 複雑度 | `cccc .` | `cccc.toml`、`.github/workflows/complexity.yml` |
| コピペ重複 | `npx --yes jscpd@5.4.3 .` | `.jscpd.json` (根拠は `.github/workflows/jscpd.yml` のコメント) |
| ミューテーション | `.github/scripts/mutation.sh` に基準 ref (`origin/master`) を渡す。`--all` で対象全体 | スクリプト冒頭のコメント、`.github/workflows/mutation.yml` |
| 脆弱性 | `bash scripts/tool.sh govulncheck ./...` | `tools/govulncheck/go.mod`、`.github/workflows/vulncheck.yml` |

ツールの版は `mise.toml` (spotter)・CI のワークフロー・`tools/` で固定している。gremlins は
`go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0` で入れ、go.mod には入れない。

運用上の判断 (設定ファイルからは読み取りにくいもの):

- **spotter**: doc-sync などの違反はドキュメントを直すのが原則。ドキュメントに影響しない変更だけ、
  コミットメッセージ末尾のトレーラで理由付きで免除する (例: `Doc-Sync: skip[README.md] 内部リファクタでフラグは不変`)。
  doc-paths / doc-links はこの CLAUDE.md も対象なので、書いたパスは実在させる。検査を変えたら
  `spotter config lint` と `spotter config explain <検査名>` で抽出結果を確かめる
- **ラチェット**: cccc の閾値・jscpd の threshold・mutation の生き残り上限 (`MAX_SURVIVING_MUTANTS`) は
  超えても上げない。関数を分割する・重複を減らす・テストを足すことで直し、実測が下がったら締める
- **等価ミュータント**: gremlins には行単位の除外が無い。ファイル除外や変異種別の無効化で消さず、上限で吸収する。
  対象パッケージ (現在は `internal/changelog` と `internal/graph`) を増やすときは `--all` でベースラインを測り直す
- **govulncheck**: 週次と手動実行のみで、push / PR の合否には使わない (脆弱性 DB の更新で同じコードでも結果が変わるため)。
  標準ライブラリの結果は解析する Go の版で決まるので、手元では `GOTOOLCHAIN=go<go.mod の版>` を付けて CI に合わせる

## パッケージ構成

`cmd/roadmapper` (cobra エントリ) → `internal/command` (サブコマンド。各層を組み合わせてファイル出力)。
純粋な層は `config` (roadmap.yml 読込・検証、既定値は `applyDefaults`)・`content` (Markdown 読込・glob)・
`graph` (DAG・循環検出)・`layout` (Goja で同梱の dagre.js を実行)・`render` (SVG / HTML / Markdown 文字列)・
`meta` (sitemap / RSS)・`changelog` (改版履歴の集約・検証)・`repo` (`.git` 探索。外部コマンド不使用)。
`server` は dev サーバ、`templates` は init 用スケルトン、`archtest` は設計上の不変条件を構文木で検査するテストだけのパッケージ、`web/` はビルド時埋め込みの HTML テンプレートと
`web/static/app.js`・`web/static/style.css`、`docs/` は roadmapper 自身で作った使い方ガイド。

直接依存: `cobra`、`goja`、`goldmark` (+ `goldmark-highlighting` / `chroma`)、`fsnotify`、`yaml.v3`、`rapid` (テスト専用)。

## コードから読み取りにくい規則

### フロントエンド (`web/static/app.js`)

- 素の JS のまま保ち、フレームワークを入れない。サイズ上限は 32KiB (32,768 バイト) で `web/invariants_test.go` が検査する。現状すでに上限付近にある
- `// TEST:*_BEGIN` / `// TEST:*_END` コメントは Go テスト (`web/*_test.go`) が Goja で該当範囲を抜き出す目印なので削除しない
- `web/` のファイルは `web.FS` 経由でのみ扱い、ビルド外から直接コピーしない (web/ 外の Go コードがパスで参照すると `internal/archtest` が検出する)
- チェックリストの初期チェック状態 (`- [x]`) は反映されない。localStorage の `tasks` で上書きする仕様

### 漏洩防止 (最重要)

- 下書きノード (roadmap.yml の `draft: true` と frontmatter の `draft: true` の OR) は、公開ビルドで
  本文・text・リンク・editPath を一切出さず `draft: true` だけを渡す。`internal/render/drafts_test.go` で検証している。
  改版履歴・検索・進捗の分母からも除外する。`build --drafts` と `dev` だけがプレビュー表示する
- アクセス解析 (`site.analytics`) は deviceId・進捗データ・シェア URL の `?p=` の値を送らない。
  シェアビューでは `node_state` を送らず、`roadmapper dev` では常に解析を無効化する。
  `track()` のペイロードは `web/invariants_test.go` が許可キーと値の参照先を検査する

### その他の不変条件

- embed FS のパスは `path.Join` (`filepath.Join` は Windows で壊れる)。FS に `filepath` 由来のパスを渡すと `internal/archtest` が検出する
- `siteURL + basePath` の結合では basePath の末尾スラッシュを必ず補う。`basePath` はページ間リンク、`assetBase` は CSS/JS への相対パス (`basePath` が空なら `"../"`)
- deploy のブランチ名は `[A-Za-z0-9._/-]+` のみ許可する (生成する CI の YAML にそのまま埋め込むため)。未指定なら `.git/HEAD` から読み、取れなければ `main`
- Mermaid は goldmark の AST レンダラーを使わず、HTML 化した後に正規表現で後処理する
- progressSync のマージはノードごとに「進んでいる方」を採用する (none < in-progress < skipped/done、同ランクは done 優先)。シェアビュー (`?p=...`) では同期しない。`endpoint` は `http://` / `https://` 必須
- 改版履歴の「更新」バッジは最終更新から 30 日以内を暦日で数え、時刻に依存しない

### content/ とノード ID の対応

`content/` は再帰スキャンし、キーを 2 種類登録する。

- 相対パスキー (常に登録): `content/frontend/html.md` → `"frontend/html"`
- 末尾名フォールバックキー: `"html"`。ルート直下のファイルが優先。複数のサブディレクトリに同名ファイルがあると
  **曖昧として登録されない** (`docs["html"]` が nil) ので、相対パスキーで参照する

## テスト

一般方針は `.claude/rules/testing.md`。それ以外に:

- 純粋関数の性質は [rapid](https://github.com/flyingmutant/rapid) のプロパティテストでも検査する (`*_prop_test.go`、関数名は `TestProp*`)。例示テストは置き換えず併存させる
  - ケース数は各パッケージの `rapid_main_test.go` の `TestMain` で 64 件に絞っている。`-rapid.checks=N` か `RAPID_CHECKS=N` を明示すればそちらが優先される
- `internal/templates/templates_test.go` が全テンプレートを strict 検証するので、テンプレートを変えたら `go test ./internal/templates/...` を通す
- `internal/command/` は純粋なヘルパのみユニットテストがあり、統合部分は手動確認
