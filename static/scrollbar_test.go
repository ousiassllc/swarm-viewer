package static_test

import (
	"strings"
	"testing"
)

// スクロールバーのカスタム（ガイド §10・B1〜B4）はダークだけで、強制カラーでは当てない。ライトは OS 標準のまま（Issue #156）。
// Chromium 121 以降は標準の scrollbar-width が auto 以外だと ::-webkit-scrollbar を無視するので、@supports の中で auto に戻す。
func TestAppCSS_ScrollbarDarkOnly(t *testing.T) {
	t.Parallel()

	css := readAppCSS(t)
	const media = "@media (prefers-color-scheme:dark) and (forced-colors:none){.scroll{"
	start := strings.Index(css, media)
	if start < 0 {
		t.Fatalf("app.css にダーク限定・forced-colors: none の .scroll が無い")
	}
	// .scroll はこのブロックの外（ライトを含む）には現れない。
	if first := strings.Index(css, ".scroll"); first != start+len(media)-len(".scroll{") {
		t.Errorf(".scroll がダーク限定のブロックの外にもある（位置 %d）", first)
	}
	block := css[start:]
	for _, want := range []string{
		".scroll{scrollbar-width:thin;scrollbar-color:var(--mute) transparent}",
		"@supports selector(::-webkit-scrollbar){.scroll{scrollbar-width:auto;scrollbar-color:auto}",
		".scroll::-webkit-scrollbar{width:8px;height:8px}",
		".scroll::-webkit-scrollbar-button{display:none}",
		".scroll::-webkit-scrollbar-thumb{background:var(--mute);border-radius:999px}",
		".scroll::-webkit-scrollbar-thumb:hover{",
		"color-mix(in srgb, var(--ink) 35%, var(--mute))",
		"color-mix(in srgb, var(--ink) 65%, var(--mute))",
	} {
		if !strings.Contains(block, want) {
			t.Errorf("ダーク限定の .scroll に %q が無い", want)
		}
	}
}
