package content

import (
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// プロパティテスト (rapid)。例示テストは glob_test.go にあり、ここでは任意の入力で成り立つ性質を検査する。

// literalSegment はワイルドカード (path.Match のメタ文字 `*` `?` `[` `\`) を含まない 1 セグメント。
var literalSegment = rapid.StringMatching(`[a-z0-9._-]{1,6}`)

// starSegment は `*` を 1 個含む (ただし `**` ではない) 1 セグメント。
var starSegment = rapid.Custom(func(t *rapid.T) string {
	pre := rapid.StringMatching(`[a-z0-9.]{0,3}`).Draw(t, "pre")
	suf := rapid.StringMatching(`[a-z0-9.]{0,3}`).Draw(t, "suf")
	return pre + "*" + suf
})

// 小さなアルファベットのセグメント。マッチする/しないの両方が十分起きるようにする。
var (
	smallNameSegment    = rapid.SampledFrom([]string{"a", "b", "c", "a.md", "b.png"})
	smallPatternSegment = rapid.SampledFrom([]string{"a", "b", "c", "*", "*.md", "**"})
)

func joinSegs(segs []string) string { return strings.Join(segs, "/") }

// ワイルドカードを含まないパターンは自分自身にだけマッチする。
func TestPropMatchGlobLiteralMatchesOnlyItself(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		pattern := joinSegs(rapid.SliceOfN(literalSegment, 1, 4).Draw(t, "pattern"))
		name := joinSegs(rapid.SliceOfN(literalSegment, 1, 4).Draw(t, "name"))
		if !MatchGlob(pattern, pattern) {
			t.Fatalf("MatchGlob(%q, %q) = false, want true", pattern, pattern)
		}
		if got, want := MatchGlob(pattern, name), pattern == name; got != want {
			t.Fatalf("MatchGlob(%q, %q) = %v, want %v", pattern, name, got, want)
		}
	})
}

// `*` は `/` を跨がない: `**` を含まないパターンがマッチする name のセグメント数はパターンと等しい。
// また各 `*` を `/` を含まない任意文字列で埋めた name には必ずマッチする。
func TestPropMatchGlobStarStaysInSegment(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		segs := rapid.SliceOfN(rapid.OneOf(literalSegment, starSegment), 1, 4).Draw(t, "segs")
		pattern := joinSegs(segs)

		// 任意の name: マッチするならセグメント数が等しい
		name := joinSegs(rapid.SliceOfN(rapid.OneOf(literalSegment, smallNameSegment), 1, 6).Draw(t, "name"))
		if MatchGlob(pattern, name) && strings.Count(name, "/") != strings.Count(pattern, "/") {
			t.Fatalf("MatchGlob(%q, %q) = true だがセグメント数が異なる", pattern, name)
		}

		// `*` を埋めた name: 必ずマッチする
		filled := make([]string, len(segs))
		for i, s := range segs {
			fill := rapid.StringMatching(`[a-z0-9._-]{0,4}`).Draw(t, "fill")
			filled[i] = strings.Replace(s, "*", fill, 1)
		}
		if f := joinSegs(filled); !MatchGlob(pattern, f) {
			t.Fatalf("MatchGlob(%q, %q) = false, want true", pattern, f)
		}

		// `*` に `/` を入れた name (セグメントが 1 つ増える) にはマッチしない
		i := rapid.IntRange(0, len(segs)-1).Draw(t, "split")
		if strings.Contains(segs[i], "*") {
			split := append([]string(nil), filled...)
			split[i] = strings.Replace(segs[i], "*", "x/y", 1)
			if s := joinSegs(split); MatchGlob(pattern, s) {
				t.Fatalf("MatchGlob(%q, %q) = true, want false (`*` が `/` を跨いだ)", pattern, s)
			}
		}
	})
}

// `**` は 0 個以上のセグメントにマッチする。prefix/**/suffix は prefix + (任意個のセグメント) + suffix に
// マッチし、末尾の `**` (suffix が空) は prefix 自身にもマッチする。
func TestPropMatchGlobDoubleStarMatchesAnyDepth(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		prefix := rapid.SliceOfN(literalSegment, 0, 3).Draw(t, "prefix")
		suffix := rapid.SliceOfN(literalSegment, 0, 3).Draw(t, "suffix")
		middle := rapid.SliceOfN(literalSegment, 0, 4).Draw(t, "middle")

		pp := append(append(append([]string(nil), prefix...), "**"), suffix...)
		np := append(append(append([]string(nil), prefix...), middle...), suffix...)
		pattern, name := joinSegs(pp), joinSegs(np)
		if !MatchGlob(pattern, name) {
			t.Fatalf("MatchGlob(%q, %q) = false, want true", pattern, name)
		}
	})
}

// `**` の連続は 1 個と等価 (例: a/**/**/b ≡ a/**/b)。
func TestPropMatchGlobRepeatedDoubleStar(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		segs := rapid.SliceOfN(smallPatternSegment, 1, 5).Draw(t, "segs")
		segs = append(segs, "**") // 必ず 1 個は `**` を含める
		segs = rapid.Permutation(segs).Draw(t, "perm")
		name := joinSegs(rapid.SliceOfN(smallNameSegment, 0, 6).Draw(t, "name"))

		// 位置 i の `**` を extra 個増やす
		var idx []int
		for i, s := range segs {
			if s == "**" {
				idx = append(idx, i)
			}
		}
		i := rapid.SampledFrom(idx).Draw(t, "dup")
		extra := rapid.IntRange(1, 3).Draw(t, "extra")
		dup := append([]string(nil), segs[:i+1]...)
		for range extra {
			dup = append(dup, "**")
		}
		dup = append(dup, segs[i+1:]...)

		orig, repeated := joinSegs(segs), joinSegs(dup)
		if a, b := MatchGlob(orig, name), MatchGlob(repeated, name); a != b {
			t.Fatalf("MatchGlob(%q, %q) = %v だが MatchGlob(%q, %q) = %v", orig, name, a, repeated, name, b)
		}
	})
}

// MatchAny(patterns, name) は「いずれかのパターンが MatchGlob でマッチする」と等価。
func TestPropMatchAnyIsDisjunction(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		patterns := rapid.SliceOfN(
			rapid.Custom(func(t *rapid.T) string {
				return joinSegs(rapid.SliceOfN(smallPatternSegment, 1, 3).Draw(t, "p"))
			}), 0, 4).Draw(t, "patterns")
		name := joinSegs(rapid.SliceOfN(smallNameSegment, 1, 4).Draw(t, "name"))

		want := false
		for _, p := range patterns {
			want = want || MatchGlob(p, name)
		}
		if got := MatchAny(patterns, name); got != want {
			t.Fatalf("MatchAny(%q, %q) = %v, want %v", patterns, name, got, want)
		}
	})
}
