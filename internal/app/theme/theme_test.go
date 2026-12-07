package theme

import (
	"fmt"
	"os"
	"regexp"
	"testing"
)

// Bone が app.css の --bone（:root のライトと、prefers-color-scheme: dark のダーク）と同じ値であること。
func TestBoneMatchesAppCSS(t *testing.T) {
	css, err := os.ReadFile("../../../static/src/css/app.css")
	if err != nil {
		t.Fatalf("app.css を読めない: %v", err)
	}
	// 宣言は ライト → ダーク の順に 1 回ずつ（--bone: #xxxxxx;）。
	matches := regexp.MustCompile(`(?m)^\s*--bone:\s*#([0-9a-fA-F]{6});`).FindAllSubmatch(css, -1)
	if len(matches) != 2 {
		t.Fatalf("app.css の --bone 宣言が %d 件（ライトとダークの 2 件を想定）", len(matches))
	}
	for i, dark := range []bool{false, true} {
		c := Bone(dark)
		got := fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B)
		if want := string(matches[i][1]); got != want {
			t.Errorf("Bone(dark=%v) = #%s、app.css の --bone は #%s", dark, got, want)
		}
	}
}

// ガイド（Issue #153）の値: ライトの地は #f5f5f4、ダークの地はベタの #0e0e0e。
func TestBoneValues(t *testing.T) {
	if got, want := Bone(false), (RGB{0xF5, 0xF5, 0xF4}); got != want {
		t.Errorf("Bone(false) = %v, want %v", got, want)
	}
	if got, want := Bone(true), (RGB{0x0E, 0x0E, 0x0E}); got != want {
		t.Errorf("Bone(true) = %v, want %v", got, want)
	}
}
