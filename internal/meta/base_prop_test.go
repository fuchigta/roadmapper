package meta

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// プロパティテスト (rapid)。SiteBase の正規化 (末尾スラッシュの付与・除去) が任意の入力で成り立つことを検査する。

var (
	// 末尾スラッシュ 0〜2 個を含みうる siteURL
	siteURLGen = rapid.StringMatching(`https?://[a-z]{1,8}\.example(/[a-z]{1,5}){0,2}/{0,2}`)
	// 空・末尾スラッシュ有無の両方を含む basePath
	basePathGen = rapid.StringMatching(`(/[a-z0-9-]{1,6}){0,3}/?`)
)

// siteURL が空なら basePath によらず空文字列を返す。
func TestPropSiteBaseEmptySiteURL(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		basePath := basePathGen.Draw(t, "basePath")
		if got := SiteBase("", basePath); got != "" {
			t.Fatalf("SiteBase(\"\", %q) = %q, want \"\"", basePath, got)
		}
	})
}

// 結果は末尾 `/` 付きで、siteURL (末尾スラッシュを除いたもの) で始まる。
func TestPropSiteBaseTrailingSlash(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		siteURL := siteURLGen.Draw(t, "siteURL")
		basePath := basePathGen.Draw(t, "basePath")
		got := SiteBase(siteURL, basePath)
		if !strings.HasSuffix(got, "/") {
			t.Fatalf("SiteBase(%q, %q) = %q: 末尾が / でない", siteURL, basePath, got)
		}
		if !strings.HasPrefix(got, strings.TrimRight(siteURL, "/")) {
			t.Fatalf("SiteBase(%q, %q) = %q: siteURL で始まらない", siteURL, basePath, got)
		}
		// スキームの "://" より後ろにスラッシュの重複が無い (生成する basePath 自体は "//" を含まない)
		if _, rest, _ := strings.Cut(got, "://"); strings.Contains(rest, "//") {
			t.Fatalf("SiteBase(%q, %q) = %q: スラッシュが重複している", siteURL, basePath, got)
		}
	})
}

// siteURL の末尾スラッシュの有無 (個数) で結果は変わらない。basePath の末尾スラッシュ 1 個の有無でも変わらない。
func TestPropSiteBaseNormalizesSlashes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		siteURL := strings.TrimRight(siteURLGen.Draw(t, "siteURL"), "/")
		basePath := strings.TrimSuffix(basePathGen.Draw(t, "basePath"), "/")
		want := SiteBase(siteURL, basePath)
		slashes := strings.Repeat("/", rapid.IntRange(1, 3).Draw(t, "slashes"))
		if got := SiteBase(siteURL+slashes, basePath); got != want {
			t.Fatalf("SiteBase(%q, %q) = %q, want %q (= SiteBase(%q, %q))", siteURL+slashes, basePath, got, want, siteURL, basePath)
		}
		if got := SiteBase(siteURL, basePath+"/"); got != want {
			t.Fatalf("SiteBase(%q, %q) = %q, want %q (= SiteBase(%q, %q))", siteURL, basePath+"/", got, want, siteURL, basePath)
		}
	})
}

// basePath が空なら結果は (末尾スラッシュを除いた) siteURL + "/" になる。
func TestPropSiteBaseEmptyBasePath(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		siteURL := siteURLGen.Draw(t, "siteURL")
		want := strings.TrimRight(siteURL, "/") + "/"
		if got := SiteBase(siteURL, ""); got != want {
			t.Fatalf("SiteBase(%q, \"\") = %q, want %q", siteURL, got, want)
		}
	})
}
