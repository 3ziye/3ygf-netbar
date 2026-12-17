// Package httpclient constructs HTTP clients for local loopback IPC.
package httpclient

import (
	"net/http"
	"time"
)

// NoProxy builds a client that bypasses system proxy settings.
// Local module-to-module calls must not be routed through an external proxy.
func NoProxy(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: nil}}
}
