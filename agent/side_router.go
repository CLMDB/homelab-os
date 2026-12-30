package main

import (
	"homelab-agent/internal/httpx"
	"net/http"
	"os"
	"strings"
)

func isSideRouterMode() bool {
	v := strings.TrimSpace(os.Getenv("HOMELAB_SIDE_ROUTER"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

// sideRouterAllowedWrite returns true for local-dashboard or read-like POST
// endpoints that remain safe in side-router observation mode (no host/network/
// firewall/proxy/container/file mutations).
func sideRouterAllowedWrite(path string) bool {
	switch path {
	case "/api/v1/auth/login",
		"/api/v1/auth/logout",
		"/api/v1/auth/password",
		"/api/v1/clients/alias",
		"/api/v1/bluetooth/alias",
		"/api/v1/floorplan/config",
		"/api/v1/floorplan/pins",
		"/api/v1/floorplan/surveys/capture",
		"/api/v1/floorplan/surveys/mark-moved",
		"/api/v1/services",
		"/api/v1/services/bind",
		"/api/v1/services/delete",
		"/api/v1/mihomo/delay",
		"/api/v1/speedtest",
		"/api/v1/speedtest/stream",
		"/api/v1/lan-speed/up",
		"/api/v1/ping",
		"/api/v1/dns/lookup",
		"/api/v1/ip-vendors/scan",
		"/api/v1/tokens",
		"/api/v1/tokens/revoke":
		return true
	}
	return false
}

// sideRouterGuard blocks mutating gateway/host/proxy/docker/file operations
// when HOMELAB_SIDE_ROUTER=1 so the console stays strictly read-only for the
// home network while keeping local dashboard preferences and diagnostics usable.
func sideRouterGuard(next http.Handler) http.Handler {
	if !isSideRouterMode() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !strings.HasPrefix(p, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		// Proxy speedtest temporarily switches Mihomo nodes even on GET stream.
		if p == "/api/v1/proxy-speedtest" || p == "/api/v1/proxy-speedtest/stream" {
			writeAPIError(w, http.StatusForbidden, httpx.CodeForbidden, "旁路由观测模式下已禁用代理测速（避免切换节点）")
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if sideRouterAllowedWrite(p) {
			next.ServeHTTP(w, r)
			return
		}
		writeAPIError(w, http.StatusForbidden, httpx.CodeForbidden, "旁路由观测模式下已禁用该写操作")
	})
}
