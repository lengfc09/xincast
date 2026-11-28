//go:build !windows

package main

import "net/url"

// windowsSystemProxy is a no-op on non-Windows platforms.
func windowsSystemProxy() *url.URL { return nil }
