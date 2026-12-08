package pages_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"

	"github.com/ousiassllc/swarm-viewer/internal/domain"
	"github.com/ousiassllc/swarm-viewer/internal/web/layout"
	"github.com/ousiassllc/swarm-viewer/internal/web/organisms"
	"github.com/ousiassllc/swarm-viewer/internal/web/pages"
	"github.com/ousiassllc/swarm-viewer/internal/web/webtest"
)

var shell = layout.BaseProps{Title: "t", CSRFToken: "csrf-test-token"} //nolint:gosec // テスト用の偽の値

func mainProps() pages.MainProps {
	conn := domain.Connection{ID: "01A", Name: "devbox", URL: "http://100.64.0.5:48120/report"}
	return pages.MainProps{
		Connection:  conn,
		Connections: []domain.Connection{conn, {ID: "01B", Name: "other"}},
		Sessions:    []domain.Session{{ID: "0", Allowed: true}, {ID: "1", Allowed: true}},
		Selected:    "1",
		Snapshot: organisms.SnapshotViewProps{
			Snapshot: domain.Snapshot{
				FetchedAt: time.Date(2026, 11, 3, 9, 0, 0, 0, time.Local),
				Report:    domain.Report{Panes: []domain.Pane{{Pos: "T1", State: domain.StateIdle, Title: "p"}}},
			},
			PollSeconds: 30,
		},
	}
}

func TestMainPage(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.MainPage(shell, mainProps()))
	webtest.MustContain(t, html,
		"接続: devbox", `hx-get="/connections/01B"`, // 接続が複数なので切替を出す
		`hx-get="/connections/01A/sessions/1"`, `hx-target="#main"`, // 更新ボタン・タブ
		`hx-get="/settings"`, `hx-get="/connections"`,
		`id="snapshot-status"`, `id="snapshot"`,
		`hx-get="/connections/01A/sessions/1/snapshot"`,
		`hx-trigger="load, every 30s, refresh from:body"`,
		"opacity-50", "前回取得 09:00", // 初回描画は直前値をグレーアウト（FR-POLL-4）
		"csrf-test-token",
	)
	webtest.MustNotContain(t, html, "100.64.0.5", "48120")
}

// 接続の切替リンクは操作対象のラベルなので 14px（T3）。
func TestMainPage_ConnectionSwitcherIs14px(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.MainContent(mainProps()))
	var checked int
	for _, a := range webtest.Elements(t, html, "a") {
		if href, _ := webtest.Attr(a, "href"); href != "/connections/01A" && href != "/connections/01B" {
			continue
		}
		class, _ := webtest.Attr(a, "class")
		if !slices.Contains(strings.Fields(class), "text-sm") || slices.Contains(strings.Fields(class), "text-xs") {
			t.Errorf("接続の切替リンクは text-sm のはず: %q", class)
		}
		checked++
	}
	if checked != 2 {
		t.Errorf("接続の切替リンクが 2 本のはず（%d 本）:\n%s", checked, html)
	}
}

// ホバーされるナビリンクと接続切替は色の遷移（.hover-fade。ガイド M1）を持つ。
func TestMainPage_HoverableLinksFadeColors(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.MainPage(shell, mainProps()))
	// ナビ（接続・設定）の 2 本と接続切替の 1 本以上。
	if n := strings.Count(html, "hover-fade"); n < 3 {
		t.Errorf("hover-fade が足りない（%d 回）:\n%s", n, html)
	}
}

// ナビのテキストリンクは共通の .text-link（下線 --mute・3px・ホバーは下線の色だけ。ガイド O7）で、ホバーの面（bg-accent-soft）を持たない。
func TestMainPage_NavLinksAreTextLinks(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.MainPage(shell, mainProps()))
	if n := strings.Count(html, `class="text-link hover-fade text-sm text-ink"`); n != 2 {
		t.Errorf("ナビのテキストリンク（接続・設定）が 2 本のはず（%d 本）:\n%s", n, html)
	}
	webtest.MustNotContain(t, html, "underline-offset-2", "decoration-mute", `text-ink underline`)
}

// 接続切替チップ（NFR-DSG-22・Issue #80）: nav の中のリンクで、枠 1px --border・角丸 --r-md・14px。ホバーと現在の接続は --accent-soft の地。
func TestMainContent_ConnectionSwitcherChips(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.MainContent(mainProps()))
	webtest.MustContain(t, html, `<nav class="flex flex-wrap gap-1" aria-label="接続の切替">`)
	var checked int
	for _, a := range webtest.Elements(t, html, "a") {
		href, _ := webtest.Attr(a, "href")
		if href != "/connections/01A" && href != "/connections/01B" {
			continue
		}
		class, _ := webtest.Attr(a, "class")
		if want := "hover-fade rounded-md border border-border px-2 py-1 text-sm text-ink hover:bg-accent-soft aria-[current=true]:bg-accent-soft"; class != want {
			t.Errorf("接続切替チップの class = %q; want %q", class, want)
		}
		current, has := webtest.Attr(a, "aria-current")
		if want := href == "/connections/01A"; has != want || (has && current != "true") {
			t.Errorf("%s の aria-current = %q（あり: %v）; 現在の接続（01A）だけ true のはず", href, current, has)
		}
		checked++
	}
	if checked != 2 {
		t.Errorf("接続切替チップが 2 本のはず（%d 本）:\n%s", checked, html)
	}
}

// 見出しのサイズ階層（NFR-DSG-21・Issue #79）: メイン画面の h1 は 16px、ほかの画面の h1 は 18px（どちらも SemiBold）。
func TestHeadingHierarchy_PageH1(t *testing.T) {
	t.Parallel()
	main := webtest.Render(t, pages.MainContent(mainProps()))
	webtest.MustContain(t, main, `<h1 class="text-base font-semibold"`)
	webtest.MustNotContain(t, main, `<h1 class="text-lg`)
	conns := webtest.Render(t, pages.ConnectionsPage(shell, pages.ConnectionsProps{}))
	webtest.MustContain(t, conns, `<h1 class="text-lg font-semibold text-ink">接続管理</h1>`)
}

func TestMainContent_SingleConnectionHasNoSwitcher(t *testing.T) {
	t.Parallel()
	p := mainProps()
	p.Connections = p.Connections[:1]
	html := webtest.Render(t, pages.MainContent(p))
	webtest.MustNotContain(t, html, "接続の切替", "<html", "csrf-token")
}

func TestMainContent_RepairHasNoPolling(t *testing.T) {
	t.Parallel()
	p := mainProps()
	p.Snapshot.Repair = true
	html := webtest.Render(t, pages.MainContent(p))
	webtest.MustNotContain(t, html, "hx-trigger", "/snapshot\"", "hx-sync")
	webtest.MustContain(t, html, `href="/pairing"`)
}

func TestPairingPage(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.PairingPage(shell, pages.PairingProps{HasConnections: true}))
	webtest.MustContain(t, html, `id="pairing-form"`, `hx-post="/pairing"`, "保存済みの接続", "<html")
	webtest.MustContain(t, html, "<summary", "注意", "<details", "発行した接続文字列は再利用しないでください。", "の出力を貼り付けてください。")
	if !strings.Contains(html, "<summary>注意</summary>") || strings.Index(html, "<details") > strings.Index(html, "発行した接続文字列は再利用しないでください。") {
		t.Error("再利用の注意は <details> の中にある")
	}
	// アコーディオンはガイドの `.acc`（枠付き）・本文は --mute（O8）。
	webtest.MustContain(t, html, `<details class="acc text-sm text-ink">`, `<p class="acc-body text-mute">発行した接続文字列は再利用しないでください。</p>`)
	webtest.MustNotContain(t, html, "が出力した接続文字列を貼り付けてください")
	webtest.MustNotContain(t, webtest.Render(t, pages.PairingContent(pages.PairingProps{})), "保存済みの接続")
}

func TestPairingDraftPage_NoTokenAndRoutes(t *testing.T) {
	t.Parallel()
	p := pages.DraftProps{DraftID: "dr_AFT-1", Name: "devbox", Host: "100.64.0.5", SessionsHint: []string{"0", "1"}, ExpiresText: "あと 4 分"}
	html := webtest.Render(t, pages.PairingDraftPage(shell, p))
	webtest.MustContain(t, html,
		"devbox", "100.64.0.5", "0, 1", "あと 4 分",
		`hx-post="/pairing/drafts/dr_AFT-1/confirm"`, `hx-post="/pairing/drafts/dr_AFT-1/discard"`,
		"接続を保存", "破棄",
	)
	// 背面の貼り付け画面の書式のヒント（`swarm-viewer://pair?…`）は出るが、接続文字列そのもの（URL・token）は出さない。
	webtest.MustNotContain(t, html, "48120", "/report", "swarm-viewer://pair?v=", "Bearer")
	webtest.MustContain(t, webtest.Render(t, pages.PairingDraftContent(pages.DraftProps{DraftID: "d"})), "申告なし")
}

// 確認は全画面ページではなく、貼り付け画面の上に開く中央モーダル（ガイド O1・O2）。
// 外側クリック・Esc は「破棄」ボタンの押下（data-dismiss）。app.js がモーダルへ引き上げるので open 付きで出す。
func TestPairingDraft_IsModalOverPairingForm(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.PairingDraftContent(pages.DraftProps{DraftID: "dr_1", Name: "devbox", Host: "100.64.0.5", HasConnections: true}))
	webtest.MustContain(t, html,
		"接続を追加", `id="pairing-form"`, `href="/connections"`, "保存済みの接続", // 背面の貼り付け画面
		`<dialog open`, "data-modal", `data-dismiss="#draft-discard"`, `aria-labelledby="draft-title"`, "rounded-xl", "surface-glass",
		`id="draft-discard"`, "この接続を追加しますか？",
	)
	// フッターのボタン列は 8px（ガイド S2）で上に 1px の線。ヘッダーに閉じる × ボタン（ガイド O2 の見本）。
	// モーダル内の入れ子パネルは、ライトは --bone・1px の border・--r-md（surface のカードにしない。ガイド §4・S1・S3）、ダークは枠・地・内側の余白を外して本文の余白だけで分ける（Issue #166）。
	webtest.MustContain(t, html, `<footer class="flex items-center justify-end gap-2 border-t border-border px-5 py-3">`, `<header class="flex items-center justify-between`, `aria-label="閉じる"`, "data-modal-close", "rounded-md border border-border bg-bone p-4 text-sm dark:border-0 dark:bg-transparent dark:p-0")
	webtest.MustNotContain(t, html, "gap-3", "rounded-lg border border-border bg-surface")
	webtest.MustNotContain(t, html, "<h1 class=\"text-lg font-semibold text-ink\">この接続を追加しますか？")
	webtest.MustNotContain(t, webtest.Render(t, pages.PairingDraftContent(pages.DraftProps{DraftID: "d"})), "保存済みの接続")
}

func TestPairingDraft_DraftIDIsEscapedInPath(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.PairingDraftContent(pages.DraftProps{DraftID: `a/b"c`}))
	webtest.MustNotContain(t, html, `a/b"c`)
	webtest.MustContain(t, html, "/pairing/drafts/a%2Fb%22c/confirm")
}

func TestPairingDraft_ConfirmError(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.PairingDraftContent(pages.DraftProps{DraftID: "d", Error: "ホストに届きません。Tailscale 接続を確認してください"}))
	webtest.MustContain(t, html, `role="alert"`, "ホストに届きません", "confirm")
}

func TestDraftExpiredPage(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.DraftExpiredPage(shell))
	webtest.MustContain(t, html, "もう一度ペアリングしてください", `href="/pairing"`, "確認画面の有効期限が切れました。",
		`role="alert"`, "data-alert", "border-l-warning", "text-warning")
	webtest.MustNotContain(t, html, "ペアリングの確認画面", "もう一度貼り付けてください")
}

func TestConnectionsAndNoSessions(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.ConnectionsPage(shell, pages.ConnectionsProps{List: organisms.ConnectionListProps{Connections: []domain.Connection{{ID: "01A", Name: "n"}}}}))
	webtest.MustContain(t, html, "接続管理", `hx-delete="/connections/01A"`, `href="/pairing"`)
	html = webtest.Render(t, pages.NoSessionsPage(shell, "devbox"))
	webtest.MustContain(t, html, "許可されたセッションがありません", "接続「devbox」:", "ホスト側でトークンの許可セッションを確認してください。")
	webtest.MustNotContain(t, html, "見られるセッションがありません")
	// 許可セッション 0 件も空状態の部品（破線の枠。ガイド S4）で出す。
	webtest.MustContain(t, html, "border-dashed")
	empty := webtest.Render(t, pages.NoSessionsContent(""))
	webtest.MustContain(t, empty, "許可されたセッションがありません", "ホスト側でトークンの許可セッションを確認してください。")
	webtest.MustNotContain(t, empty, "接続「")
}

func TestConnectionErrorContent_IsDangerAlert(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.ConnectionErrorContent(pages.ConnectionErrorProps{ConnectionID: "01A", Name: "devbox", Err: &domain.FetchError{Kind: domain.ErrProtocol}}))
	webtest.MustContain(t, html, "接続できません", `role="alert"`, "data-alert", "border-l-danger", "text-danger", "接続「devbox」: ", `href="/connections"`)
	webtest.MustNotContain(t, html, `<p class="text-sm text-ink">接続「`)
}

func TestSettingsPage(t *testing.T) {
	t.Parallel()
	html := webtest.Render(t, pages.SettingsPage(shell, pages.SettingsProps{Form: organisms.SettingsFormProps{Settings: domain.DefaultSettings()}}))
	webtest.MustContain(t, html, `id="settings-form"`, `hx-put="/settings"`, "デバッグログ", "閉じる")
}

func TestRecoveryPage(t *testing.T) {
	t.Parallel()
	for reason, tt := range map[pages.RecoveryReason]struct{ want, kind string }{
		pages.RecoveryCorrupt:      {"壊れている可能性", "danger"},
		pages.RecoverySchemaTooNew: {"より新しい版", "warning"},
		"whatever":                 {"壊れている可能性", "danger"},
	} {
		html := webtest.Render(t, pages.RecoveryPage(shell, pages.RecoveryProps{Reason: reason}))
		// 状態はアイコン＋左の状態色の帯の Alert で伝える（C4）。data-recovery-reason は Alert の属性に載る。
		webtest.MustContain(t, html, tt.want, "data-alert", `data-recovery-reason="`+string(reason)+`"`, "border-l-"+tt.kind, "text-"+tt.kind, `hx-post="/recovery/reset"`, `hx-confirm=`, "保存データを初期化する", "秘密領域に残ります",
			`data-confirm-title="保存データを初期化"`, `data-confirm-label="初期化する"`)
	}
	webtest.MustContain(t, webtest.Render(t, pages.RecoveryContent(pages.RecoveryProps{Error: "初期化に失敗しました"})), "初期化に失敗しました")
}

// どの画面にも、token・Authorization・接続 URL の全体が出ない。
func TestAllPages_NeverContainTokenLikeStrings(t *testing.T) {
	t.Parallel()
	const fakeToken = "test-token-not-secret"
	conn := domain.Connection{ID: "01A", Name: "devbox", URL: "http://100.64.0.5:48120/report"}
	comps := map[string]templ.Component{
		"main":     pages.MainPage(shell, mainProps()),
		"pairing":  pages.PairingPage(shell, pages.PairingProps{Form: organisms.PairingFormProps{Error: "e"}}),
		"draft":    pages.PairingDraftPage(shell, pages.DraftProps{DraftID: "d", Name: "n", Host: "100.64.0.5"}),
		"expired":  pages.DraftExpiredPage(shell),
		"conns":    pages.ConnectionsPage(shell, pages.ConnectionsProps{List: organisms.ConnectionListProps{Connections: []domain.Connection{conn}}}),
		"nosess":   pages.NoSessionsPage(shell, "n"),
		"settings": pages.SettingsPage(shell, pages.SettingsProps{}),
		"recovery": pages.RecoveryPage(shell, pages.RecoveryProps{}),
	}
	for name, c := range comps {
		html := webtest.Render(t, c)
		for _, banned := range []string{fakeToken, "Authorization", "Bearer", "token=", "http://100.64.0.5"} {
			if strings.Contains(html, banned) {
				t.Errorf("%s: %q が含まれている", name, banned)
			}
		}
	}
}
