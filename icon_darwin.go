//go:build darwin

package main

import _ "embed"

// appIcon は macOS の起動中の Dock に出る画像。Wails は application.Options.Icon を
// NSApp setApplicationIconImage で Dock に渡し、.icns を上書きするので、Apple の 824 グリッド版を使う。
// Linux のパッケージ・他 OS が使う build/appicon.png とは別の素材にしている。
//
//go:embed build/darwin/appicon-dock.png
var appIcon []byte
