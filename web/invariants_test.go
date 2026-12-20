package web_test

import (
	"regexp"
	"strings"
	"testing"
)

// appJSMaxBytes は app.js のサイズ上限 (CLAUDE.md・architecture.md の目標「32KB 以内」)。
// 上限は上げない。超えたら app.js を削って収める。
const appJSMaxBytes = 32 * 1024

func TestAppJSSize(t *testing.T) {
	s, err := readAppJS()
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	if len(s) > appJSMaxBytes {
		t.Errorf("app.js は %d バイトで、上限 %d バイトを超えています", len(s), appJSMaxBytes)
	}
}

var (
	// track の呼び出し全件と、そのうち「イベント名がリテラル・ペイロードがオブジェクトリテラル」の形のもの。
	// 両者の件数が一致しなければ、検査できない形 (変数やスプレッドで組み立てたペイロード) が混ざっている
	trackCallRe    = regexp.MustCompile(`\btrack\(`)
	trackLiteralRe = regexp.MustCompile(`\btrack\('([a-z_]+)', \{([^{}]*)\}\)`)
	adapterCallRe  = regexp.MustCompile(`roadmapperTrack(?:\?\.)?\(`)
	payloadKeyRe   = regexp.MustCompile(`^\s*([A-Za-z_$][\w$]*)\s*(?::\s*(.*?))?\s*$`)
	// 解析に送ってはならない値 (deviceId・進捗データ・シェア URL の ?p=) に繋がる識別子
	forbiddenValueRe = regexp.MustCompile(`(?i)device|progress|tasks|localStorage|location|search|share`)
)

// 解析イベントのペイロードに使ってよいキー。増やすときは README のイベント表と
// 「送らない値」(CLAUDE.md の漏洩防止) に反しないかを確かめてから足す。
var allowedPayloadKeys = map[string]bool{"roadmap": true, "node": true, "state": true, "url": true}

// TestTrackPayloadsExcludeSensitiveValues は app.js の全 track 呼び出しを静的に調べ、
// deviceId・進捗データ・シェア URL の値を解析に渡していないことを確かめる。
func TestTrackPayloadsExcludeSensitiveValues(t *testing.T) {
	s, err := readAppJS()
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	if n := len(adapterCallRe.FindAllString(s, -1)); n != 1 {
		t.Errorf("roadmapperTrack の呼び出しが %d 件あります。送信は track() の 1 か所に集約してください", n)
	}
	calls := trackCallRe.FindAllString(s, -1)
	literals := trackLiteralRe.FindAllStringSubmatch(s, -1)
	if len(literals) == 0 || len(calls) != len(literals) {
		t.Fatalf("track 呼び出し %d 件のうち、track('name', { ... }) の形は %d 件です。ペイロードはオブジェクトリテラルで直接書いてください", len(calls), len(literals))
	}
	for _, m := range literals {
		for _, field := range strings.Split(m[2], ",") {
			checkPayloadField(t, m[1], field)
		}
	}
}

func checkPayloadField(t *testing.T, event, field string) {
	t.Helper()
	if strings.TrimSpace(field) == "" {
		return
	}
	kv := payloadKeyRe.FindStringSubmatch(field)
	if kv == nil {
		t.Errorf("%s: ペイロードの要素 %q を解釈できません", event, field)
		return
	}
	key, value := kv[1], kv[2]
	if value == "" {
		value = key // 省略記法 { node }
	}
	if !allowedPayloadKeys[key] {
		t.Errorf("%s: 許可されていないキー %q を送っています", event, key)
	}
	if forbiddenValueRe.MatchString(value) {
		t.Errorf("%s: キー %q の値 %q は送ってはならない値に繋がっています", event, key, value)
	}
}
