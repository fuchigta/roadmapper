package render

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// プロパティテスト (rapid)。DeriveColors の派生色 (RGB→HSL→RGB) の性質を任意の色で検査する。

var lowerHex6Re = regexp.MustCompile(`^#[0-9a-f]{6}$`)

type rgb8 struct{ r, g, b int }

func (c rgb8) hex() string { return fmt.Sprintf("#%02x%02x%02x", c.r, c.g, c.b) }

var rgbGen = rapid.Custom(func(t *rapid.T) rgb8 {
	return rgb8{
		r: rapid.IntRange(0, 255).Draw(t, "r"),
		g: rapid.IntRange(0, 255).Draw(t, "g"),
		b: rapid.IntRange(0, 255).Draw(t, "b"),
	}
})

// hslLightness は "#rrggbb" の HSL の L ((max+min)/2) を本番コードの変換を使わずに求める。
func hslLightness(t *rapid.T, hex string) float64 {
	v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		t.Fatalf("16 進のパースに失敗 %q: %v", hex, err)
	}
	r, g, b := int(v>>16&0xff), int(v>>8&0xff), int(v&0xff)
	return float64(max(r, g, b)+min(r, g, b)) / 2 / 255
}

// Base は入力をそのまま返し、Light は小文字 16 進 6 桁の "#rrggbb" 形式になる。
// 3 桁形式・大文字の入力も受け付け、Light は 6 桁小文字に展開した入力と同じになる。
func TestPropDeriveColorsFormat(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := rgbGen.Draw(t, "rgb")
		hex := c.hex()
		if rapid.Bool().Draw(t, "upper") {
			hex = strings.ToUpper(hex)
		}
		got := DeriveColors(hex)
		if got.Base != hex {
			t.Fatalf("DeriveColors(%q).Base = %q, want %q", hex, got.Base, hex)
		}
		if !lowerHex6Re.MatchString(got.Light) {
			t.Fatalf("DeriveColors(%q).Light = %q: #rrggbb (小文字) 形式でない", hex, got.Light)
		}

		short := fmt.Sprintf("#%x%x%x", c.r>>4, c.g>>4, c.b>>4)
		long := fmt.Sprintf("#%x%x%x%x%x%x", c.r>>4, c.r>>4, c.g>>4, c.g>>4, c.b>>4, c.b>>4)
		if a, b := DeriveColors(short).Light, DeriveColors(long).Light; a != b {
			t.Fatalf("DeriveColors(%q).Light = %q だが DeriveColors(%q).Light = %q", short, a, long, b)
		}
	})
}

// 無彩色 (r=g=b) の入力は無彩色のまま返る。
func TestPropDeriveColorsAchromatic(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		v := rapid.IntRange(0, 255).Draw(t, "v")
		hex := rgb8{v, v, v}.hex()
		light := DeriveColors(hex).Light
		if light[1:3] != light[3:5] || light[3:5] != light[5:7] {
			t.Fatalf("DeriveColors(%q).Light = %q: 無彩色でない", hex, light)
		}
	})
}

// Light の L は min(L+0.42, 0.95) に一致する (uint8 への切り捨て誤差 1/255 以内)。
// したがって入力の L が上限 0.95 未満なら Light は入力より暗くならない。
//
// 「Light は常に Base より明るい (L が真に大きい)」は成り立たない: 入力の L が 0.95 を超えると
// 上限で飽和して Light の方が暗くなり (例: #ffffff → L=0.95)、0.9471 付近以上では切り捨てで
// L が同じになる (例: #e5e5ff → #e5e5ff)。そのため真に大きいことは検査しない。
func TestPropDeriveColorsLightness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		hex := rgbGen.Draw(t, "rgb").hex()
		light := DeriveColors(hex).Light
		l, ll := hslLightness(t, hex), hslLightness(t, light)

		want := math.Min(l+0.42, 0.95)
		if math.Abs(ll-want) > 1.0/255 {
			t.Fatalf("DeriveColors(%q).Light = %q: L = %.4f, want %.4f ± 1/255 (入力 L = %.4f)", hex, light, ll, want, l)
		}
		if l < 0.95 && ll < l {
			t.Fatalf("DeriveColors(%q).Light = %q: L = %.4f が入力の L = %.4f より暗い", hex, light, ll, l)
		}
	})
}
