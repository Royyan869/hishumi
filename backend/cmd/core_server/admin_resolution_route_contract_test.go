package main

import (
	"os"
	"strings"
	"testing"
)

// The Admin Resolution workflow has ONE authority and ONE capability:
// finance.resolution.manage. Alert visibility (governance.alert.read) must never
// be sufficient for list, detail, decision, or settlement retry.
func TestAdminResolutionRoutes_RequireFinanceResolutionManage(t *testing.T) {
	src, err := os.ReadFile("routes_core.go")
	if err != nil {
		t.Fatalf("read routes_core.go: %v", err)
	}
	code := string(src)

	routes := []struct {
		name    string
		route   string
		handler string
	}{
		{
			name:    "list",
			route:   `adminRoutes.GET("/resolution-cases",`,
			handler: "deps.AdminResolutionHandler.List",
		},
		{
			name:    "detail",
			route:   `adminRoutes.GET("/resolution-cases/:id",`,
			handler: "deps.AdminResolutionHandler.Detail",
		},
		{
			name:    "decision",
			route:   `adminRoutes.POST("/resolution-cases/:id/decision",`,
			handler: "deps.AdminResolutionHandler.Decide",
		},
		{
			name:    "settlement retry",
			route:   `adminRoutes.POST("/resolution-cases/:id/retry-settlement",`,
			handler: "deps.AdminResolutionHandler.RetrySettlement",
		},
	}

	for _, tc := range routes {
		t.Run(tc.name, func(t *testing.T) {
			idx := strings.Index(code, tc.route)
			if idx < 0 {
				t.Fatalf("MISSING: %s", tc.route)
			}
			block := code[idx : idx+320]
			if !strings.Contains(block, `middleware.RequireCapability("finance.resolution.manage")`) {
				t.Fatalf("%s must require finance.resolution.manage", tc.route)
			}
			if !strings.Contains(block, tc.handler) {
				t.Fatalf("%s must route to %s", tc.route, tc.handler)
			}
			if strings.Contains(block, `governance.alert.read`) {
				t.Fatalf("%s must not be gated by alert-read capability", tc.route)
			}
		})
	}
}
