//go:build !darwin

package build

// DockIcon は macOS 以外では使わない（nil）。AppIcon が Dock 以外の全部を担う。
var DockIcon []byte
