//go:build !darwin || !cgo || purego

package app

import "github.com/wailsapp/wails/v3/pkg/application"

// disableToolbarMenu does nothing: only macOS has a native toolbar.
func disableToolbarMenu(*application.WebviewWindow) {}
