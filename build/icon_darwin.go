//go:build darwin

package build

import _ "embed"

// DockIcon は macOS の起動中の Dock に出す画像（Apple の 824 グリッド版）。
// Wails は application.Options.Icon を NSApp setApplicationIconImage で Dock に渡して .icns を上書きするので、
// Dock にだけ別の素材を渡す。
//
//go:embed darwin/appicon-dock.png
var DockIcon []byte
