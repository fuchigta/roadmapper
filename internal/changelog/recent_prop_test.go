package changelog

import (
	"testing"
	"time"

	"pgregory.net/rapid"
)

// プロパティテスト (rapid)。Recent の暦日判定を任意の now (日付・時刻・タイムゾーン) と days で検査する。
// 例示テスト (TestRecent / TestRecentBoundary など) は changelog_test.go にある。

// nowGen は 2000〜2099 年の任意の日時を、UTC-12:00〜UTC+14:00 の任意の固定ゾーン (15 分刻み) で返す。
var nowGen = rapid.Custom(func(t *rapid.T) time.Time {
	offset := rapid.IntRange(-12*4, 14*4).Draw(t, "offset15m") * 15 * 60
	loc := time.FixedZone("Z", offset)
	base := time.Date(2000, 1, 1, 0, 0, 0, 0, loc)
	return base.Add(time.Duration(rapid.Int64Range(0, 100*365*24*3600).Draw(t, "sec")) * time.Second)
})

// daysBefore は now の (now のロケーションでの) 日付から k 日前の日付を、parseDate と同じく UTC 0 時で返す。
// k が負なら未来の日付になる。
func daysBefore(now time.Time, k int) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d-k, 0, 0, 0, 0, time.UTC)
}

// today から days 日前までを含み、days+1 日前より古いものと未来日は含まない。
func TestPropRecentBoundary(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		now := nowGen.Draw(t, "now")
		days := rapid.IntRange(0, 400).Draw(t, "days")
		// 一様な k だけだと境界 (0 / days) の前後に当たりにくいので、境界付近も半分程度の確率で選ぶ
		k := rapid.OneOf(
			rapid.IntRange(-5, days+5),
			rapid.SampledFrom([]int{-1, 0, 1, days - 1, days, days + 1}),
		).Draw(t, "k")
		updated := daysBefore(now, k)

		got := Recent(map[string]time.Time{"n": updated}, now, days)["n"]
		if want := 0 <= k && k <= days; got != want {
			t.Fatalf("Recent(updated=%s, now=%v, days=%d)[n] = %v, want %v (%d 日前)",
				updated.Format("2006-01-02"), now, days, got, want, k)
		}
	})
}

// 時刻には依存しない: now と同じ日付 (now のロケーション) の別の時刻でも結果は同じ。
func TestPropRecentIgnoresTimeOfDay(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		now := nowGen.Draw(t, "now")
		y, m, d := now.Date()
		sec := rapid.IntRange(0, 24*3600-1).Draw(t, "sec")
		other := time.Date(y, m, d, 0, 0, sec, 0, now.Location())
		days := rapid.IntRange(0, 60).Draw(t, "days")

		updated := map[string]time.Time{}
		for i, k := range rapid.SliceOfN(rapid.IntRange(-3, 65), 0, 8).Draw(t, "ks") {
			updated[string(rune('a'+i))] = daysBefore(now, k)
		}
		a, b := Recent(updated, now, days), Recent(updated, other, days)
		if len(a) != len(b) {
			t.Fatalf("now=%v と %v で結果が異なる: %v vs %v", now, other, a, b)
		}
		for id := range a {
			if !b[id] {
				t.Fatalf("now=%v と %v で結果が異なる: %v vs %v", now, other, a, b)
			}
		}
	})
}

// days=0 なら当日のものだけが含まれる。
func TestPropRecentZeroDaysOnlyToday(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		now := nowGen.Draw(t, "now")
		k := rapid.IntRange(-30, 30).Draw(t, "k")
		got := Recent(map[string]time.Time{"n": daysBefore(now, k)}, now, 0)["n"]
		if want := k == 0; got != want {
			t.Fatalf("Recent(%d 日前, now=%v, days=0)[n] = %v, want %v", k, now, got, want)
		}
	})
}
