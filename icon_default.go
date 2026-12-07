//go:build !darwin

package main

import _ "embed"

// appIcon はウィンドウ・トレイ・Linux のパッケージと同じ素材（build/appicon.png）。
//
//go:embed build/appicon.png
var appIcon []byte
