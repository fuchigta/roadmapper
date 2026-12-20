package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// moduleRoot はリポジトリのルート (このパッケージから 2 階層上)。
const moduleRoot = "../.."

// goFile はルートからの相対パス (/ 区切り) と構文木の組。
type goFile struct {
	rel  string
	ast  *ast.File
	test bool
}

// loadGoFiles はモジュール内の Go ファイルを全て構文解析して返す。
// testdata・vendor・別モジュール (go.mod を持つサブディレクトリ、例: tools/) は対象外。
func loadGoFiles(t *testing.T) []goFile {
	t.Helper()
	fset := token.NewFileSet()
	var files []goFile
	err := filepath.WalkDir(moduleRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return skipDir(p, d.Name())
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(moduleRoot, p)
		if err != nil {
			return err
		}
		files = append(files, goFile{rel: filepath.ToSlash(rel), ast: f, test: strings.HasSuffix(p, "_test.go")})
		return nil
	})
	if err != nil {
		t.Fatalf("Go ファイルの走査に失敗: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("Go ファイルが 1 件も見つかりません")
	}
	return files
}

func skipDir(p, name string) error {
	if p == moduleRoot {
		return nil
	}
	if name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") {
		return filepath.SkipDir
	}
	if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
		return filepath.SkipDir
	}
	return nil
}

// execAllowed は os/exec の import を例外として認めるファイルと理由。
// 実行時に外部コマンドが無くても機能が欠けるだけで、動作は続けられるものに限る。
var execAllowed = map[string]string{
	"internal/command/deploy.go": "既存ファイルとの差分表示に diff を使う。diff が無ければ表示を省くだけ",
}

// forbiddenImports は外部ランタイム依存ゼロ (シングルバイナリ) を破る import。
var forbiddenImports = map[string]string{
	"C":       "cgo を使うとシングルバイナリでなくなる",
	"os/exec": "外部コマンドの実行は外部ランタイム依存になる",
	"plugin":  "共有ライブラリの動的読み込みは外部ランタイム依存になる",
}

func TestNoExternalRuntimeImports(t *testing.T) {
	for _, f := range loadGoFiles(t) {
		if f.test {
			continue
		}
		for _, imp := range f.ast.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			reason, ok := forbiddenImports[p]
			if !ok {
				continue
			}
			if _, allowed := execAllowed[f.rel]; allowed && p == "os/exec" {
				continue
			}
			t.Errorf("%s: %q を import しています (%s)", f.rel, p, reason)
		}
	}
}

// ioFSPathFuncs は io/fs の関数のうち、第 2 引数にパスを取るもの。
var ioFSPathFuncs = map[string]bool{
	"ReadFile": true, "ReadDir": true, "Stat": true, "Sub": true, "Glob": true, "WalkDir": true,
}

// embedFSMethods は embed.FS のメソッドのうち、第 1 引数にパスを取るもの。
var embedFSMethods = map[string]bool{"Open": true, "ReadFile": true, "ReadDir": true}

// TestEmbedFSPathsAvoidFilepath は embed FS (web.FS・templates.FS) と io/fs の関数に渡すパスが
// path/filepath で組まれていないことを確かめる (Windows で \ 区切りになり読めなくなる)。
// 引数に filepath.* の呼び出しがあるか、同じ関数内で filepath.* の結果を代入した変数を渡していれば違反とする。
func TestEmbedFSPathsAvoidFilepath(t *testing.T) {
	for _, f := range loadGoFiles(t) {
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			tainted := filepathAssigned(fn.Body)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if arg := fsPathArg(n); arg != nil && usesFilepath(arg, tainted) {
					t.Errorf("%s (%s): FS に渡すパスを path/filepath で組んでいます。path.Join を使ってください", f.rel, fn.Name.Name)
				}
				return true
			})
		}
	}
}

// fsPathArg は n が FS へのパス指定を伴う呼び出しなら、そのパス引数を返す。
func fsPathArg(n ast.Node) ast.Expr {
	call, ok := n.(*ast.CallExpr)
	if !ok {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	if isIdent(sel.X, "fs") && ioFSPathFuncs[sel.Sel.Name] && len(call.Args) >= 2 {
		return call.Args[1]
	}
	if isEmbedFS(sel.X) && embedFSMethods[sel.Sel.Name] && len(call.Args) >= 1 {
		return call.Args[0]
	}
	return nil
}

// isEmbedFS は x が FS (同じパッケージ内) または pkg.FS (web.FS・templates.FS) かを返す。
func isEmbedFS(x ast.Expr) bool {
	if isIdent(x, "FS") {
		return true
	}
	sel, ok := x.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "FS"
}

func isIdent(x ast.Expr, name string) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == name
}

// filepathAssigned は body の中で filepath.* の結果を含む式を代入された変数名の集合を返す。
func filepathAssigned(body *ast.BlockStmt) map[string]bool {
	out := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.AssignStmt:
			markTainted(out, s.Lhs, s.Rhs)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(s.Names))
			for i, name := range s.Names {
				lhs[i] = name
			}
			markTainted(out, lhs, s.Values)
		}
		return true
	})
	return out
}

func markTainted(out map[string]bool, lhs, rhs []ast.Expr) {
	for i, l := range lhs {
		id, ok := l.(*ast.Ident)
		if !ok {
			continue
		}
		// a, b := f() のように左右の数が合わない場合は右辺全体で判定する
		src := rhs
		if len(lhs) == len(rhs) {
			src = rhs[i : i+1]
		}
		for _, r := range src {
			if usesFilepath(r, nil) {
				out[id.Name] = true
			}
		}
	}
}

// usesFilepath は式 e が filepath.* の呼び出しか、tainted の変数を含むかを返す。
// filepath.ToSlash は / 区切りに直す関数なので、その呼び出しの中は見ない。
func usesFilepath(e ast.Expr, tainted map[string]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && isIdent(sel.X, "filepath") && sel.Sel.Name == "ToSlash" {
				return false
			}
		case *ast.SelectorExpr:
			if isIdent(x.X, "filepath") {
				found = true
			}
		case *ast.Ident:
			if tainted[x.Name] {
				found = true
			}
		}
		return !found
	})
	return found
}

// webAssetPathRe は web/ のアセットをディスク上のパスで指す文字列。
var webAssetPathRe = regexp.MustCompile(`(^|/)web/(static|templates)(/|$)`)

// TestWebAssetsOnlyViaEmbedFS は web/ の外の Go コードが web/static・web/templates を
// ディスク上のパスで参照していないことを確かめる (アセットは web.FS 経由でのみ扱う)。
func TestWebAssetsOnlyViaEmbedFS(t *testing.T) {
	for _, f := range loadGoFiles(t) {
		if strings.HasPrefix(f.rel, "web/") || strings.HasPrefix(f.rel, "internal/archtest/") {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if s, err := strconv.Unquote(lit.Value); err == nil && webAssetPathRe.MatchString(s) {
				t.Errorf("%s: web/ のアセットをパス %q で直接参照しています。web.FS 経由で読んでください", f.rel, s)
			}
			return true
		})
	}
}
