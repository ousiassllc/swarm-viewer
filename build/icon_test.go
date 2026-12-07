package build

import (
	"crypto/md5" //nolint:gosec // 素材の取り違えを見分ける指紋で、セキュリティには使わない
	"encoding/hex"
	"os"
	"runtime"
	"testing"
)

const (
	// 578fd79e の親コミットの build/appicon.png。Linux のパッケージが使う素材で、グリッド版にしない。
	appIconMD5 = "e9591c09d200ddaa0211cc962dd087ef"
	// Apple の 824 グリッド版。macOS の起動中の Dock だけが使う。
	dockIconMD5 = "1ea559d8b772c3f27ab8f7ad5a75fd57"
)

func sum(b []byte) string {
	h := md5.Sum(b) //nolint:gosec // 同上
	return hex.EncodeToString(h[:])
}

// Linux のパッケージと同じ素材（AppIcon）が、Dock 用のグリッド版に置き換わっていない。
func TestAppIconStaysOnLinuxMaterial(t *testing.T) {
	if got := sum(AppIcon); got != appIconMD5 {
		t.Errorf("AppIcon md5 = %s, want %s", got, appIconMD5)
	}
	onDisk, err := os.ReadFile("appicon.png")
	if err != nil {
		t.Fatal(err)
	}
	if got := sum(onDisk); got != appIconMD5 {
		t.Errorf("build/appicon.png md5 = %s, want %s", got, appIconMD5)
	}
}

// Dock 用のグリッド版は build/darwin/ に置き、darwin のビルドだけが DockIcon として埋め込む。
func TestDockIconIsDarwinOnly(t *testing.T) {
	onDisk, err := os.ReadFile("darwin/appicon-dock.png")
	if err != nil {
		t.Fatal(err)
	}
	if got := sum(onDisk); got != dockIconMD5 {
		t.Errorf("build/darwin/appicon-dock.png md5 = %s, want %s", got, dockIconMD5)
	}

	if runtime.GOOS == "darwin" {
		if got := sum(DockIcon); got != dockIconMD5 {
			t.Errorf("DockIcon md5 = %s, want %s", got, dockIconMD5)
		}
		return
	}
	if DockIcon != nil {
		t.Errorf("DockIcon on %s = %d bytes, want nil", runtime.GOOS, len(DockIcon))
	}
}
