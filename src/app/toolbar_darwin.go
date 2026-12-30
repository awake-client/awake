//go:build darwin && cgo && !purego

package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa

#import <Cocoa/Cocoa.h>

// Key-value coding keeps this building with an SDK older than macOS 15, which
// introduced the property.
static void disableToolbarMenu(void *window) {
	NSToolbar *toolbar = [(NSWindow *)window toolbar];
	if ([toolbar respondsToSelector:NSSelectorFromString(@"setAllowsDisplayModeCustomization:")]) {
		[toolbar setValue:@NO forKey:@"allowsDisplayModeCustomization"];
	}
}
*/
import "C"

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// disableToolbarMenu removes the native menu, "Icon and Text", "Icon Only" and
// "Text Only", that a right click on the title bar opens. The native toolbar is
// empty, and only there to inset the traffic lights. Versions of macOS before
// 15 offer no way to remove the menu, and keep it.
func disableToolbarMenu(window *application.WebviewWindow) {
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		application.InvokeSync(func() {
			if native := window.NativeWindow(); native != nil {
				C.disableToolbarMenu(native)
			}
		})
	})
}
