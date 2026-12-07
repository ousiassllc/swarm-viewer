// Package build は build/ の素材のうち、実行ファイルに埋め込むアイコンを持つ。
package build

import _ "embed"

// AppIcon はウィンドウ・トレイ・Linux のパッケージ（build/linux/Taskfile.yml・nfpm.yaml）が使う素材。
//
//go:embed appicon.png
var AppIcon []byte
