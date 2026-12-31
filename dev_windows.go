//go:build dev && windows

package main

import (
	"os"
	"strings"
)

// init trusts WebView2's local dev hostname under Wails v2.17+ dev server host validation.
func init() {
	const webViewDevHost = "wails.localhost"
	current := os.Getenv("WAILS_DEV_ALLOWED_HOSTS")
	for _, entry := range strings.Split(current, ",") {
		if strings.EqualFold(strings.TrimSpace(entry), webViewDevHost) {
			return
		}
	}
	if strings.TrimSpace(current) == "" {
		_ = os.Setenv("WAILS_DEV_ALLOWED_HOSTS", webViewDevHost)
		return
	}
	_ = os.Setenv("WAILS_DEV_ALLOWED_HOSTS", current+","+webViewDevHost)
}
