//go:build windows

package main

import (
	"net/url"
	"strings"
	"sync"

	"golang.org/x/sys/windows/registry"
)

var (
	sysProxyOnce sync.Once
	sysProxyURL  *url.URL
)

// windowsSystemProxy reads the system proxy from the registry. It is cached
// and reads the registry natively: spawning reg.exe from a GUI app flashed a
// console host window (Windows Terminal) on every HTTP connection.
func windowsSystemProxy() *url.URL {
	sysProxyOnce.Do(func() {
		k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
		if err != nil {
			return
		}
		defer k.Close()
		if en, _, err := k.GetIntegerValue("ProxyEnable"); err != nil || en != 1 {
			return
		}
		addr, _, err := k.GetStringValue("ProxyServer")
		if err != nil {
			return
		}
		addr = strings.TrimSpace(addr)
		if addr == "" {
			return
		}
		if !strings.Contains(addr, "://") {
			addr = "http://" + addr
		}
		if u, err := url.Parse(addr); err == nil {
			sysProxyURL = u
		}
	})
	return sysProxyURL
}
