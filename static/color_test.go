package static_test

import (
	"regexp"
	"testing"
)

var muteRE = regexp.MustCompile(`--mute:\s*(#[0-9a-fA-F]{3,8})`)

// --mute はライトとダークで値が違う（ガイド C6: Light #6b6b6e / Dark #8b8b8e）。
// ライトの #8b8b8e は bone・surface 上で通常テキストの AA（4.5:1）に届かない。
func TestAppCSS_MuteDiffersBetweenLightAndDark(t *testing.T) {
	t.Parallel()

	dark, rest := darkBlocksAndRest(t, readAppCSS(t))
	light := muteRE.FindStringSubmatch(rest)
	if light == nil || light[1] != "#6b6b6e" {
		t.Errorf("ライトの --mute は #6b6b6e: %v", light)
	}
	darkValue := muteRE.FindStringSubmatch(dark)
	if darkValue == nil || darkValue[1] != "#8b8b8e" {
		t.Errorf("ダークの --mute は #8b8b8e: %v", darkValue)
	}
}

var (
	boneRE    = regexp.MustCompile(`--bone:\s*(#[0-9a-fA-F]{3,8})`)
	surfaceRE = regexp.MustCompile(`--surface:\s*(#[0-9a-fA-F]{3,8})`)
)

// 地（--bone）と面（--surface）の値（Issue #153）。ダークの地はベタの #0e0e0e・面は #1c1c1a。ライトは #f5f5f4 / #ffffff のまま（CSS は minify 済みなので #ffffff は #fff になる）。
func TestAppCSS_BoneAndSurface(t *testing.T) {
	t.Parallel()

	dark, rest := darkBlocksAndRest(t, readAppCSS(t))
	for _, c := range []struct {
		name  string
		re    *regexp.Regexp
		light string
		dark  string
	}{
		{"--bone", boneRE, "#f5f5f4", "#0e0e0e"},
		{"--surface", surfaceRE, "#fff", "#1c1c1a"},
	} {
		if m := c.re.FindStringSubmatch(rest); m == nil || m[1] != c.light {
			t.Errorf("ライトの %s は %s: %v", c.name, c.light, m)
		}
		if m := c.re.FindStringSubmatch(dark); m == nil || m[1] != c.dark {
			t.Errorf("ダークの %s は %s: %v", c.name, c.dark, m)
		}
	}
}
