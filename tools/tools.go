//go:build tools

// Package tools keeps build-tool modules in go.mod.
// gomobile bind needs golang.org/x/mobile/bind in the module.
package tools

import _ "golang.org/x/mobile/bind"
