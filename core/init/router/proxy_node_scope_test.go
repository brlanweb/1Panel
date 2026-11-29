package router

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestIsNodeScopedCoreAPI(t *testing.T) {
	cases := map[string]bool{
		// panel-scoped: follow the switched node
		"/api/v2/core/logs/operation":          true,
		"/api/v2/core/logs/login":              true,
		"/api/v2/core/logs/clean":              true,
		"/api/v2/core/settings/search":         true,
		"/api/v2/core/settings/search/base":    true,
		"/api/v2/core/settings/upgrade":        true,
		"/api/v2/core/settings/upgrade/status": true,
		"/api/v2/core/settings/memo":           true,
		"/api/v2/core/backups":                 true,
		"/api/v2/core/hosts/diagnostics/run":   true,
		// master-only
		"/api/v2/core/settings/terminal/search": false,
		"/api/v2/core/settings/ssl/reload":      false,
		"/api/v2/core/auth/login":               false,
		"/api/v2/core/cluster/nodes/search":     false,
		"/api/v2/core/commands/search":          false,
		"/api/v2/core/script/search":            false,
		"/api/v2/core/groups/search":            false,
		"/api/v2/core/logsx":                    false,
		"/api/v2/core/logs/../auth/login":       false,
	}
	for p, want := range cases {
		if got := isNodeScopedCoreAPI(p); got != want {
			t.Errorf("isNodeScopedCoreAPI(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestIsExplicitNodeCoreAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	check := func(target string, want bool) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("POST", target, nil)
		if got := isExplicitNodeCoreAPI(c, c.Request.URL.Path); got != want {
			t.Errorf("isExplicitNodeCoreAPI(%q) = %v, want %v", target, got, want)
		}
	}
	check("/api/v2/core/groups/search?operateNode=node1", true)
	check("/api/v2/core/groups/search", false)
	check("/api/v2/core/groups/search?operateNode=undefined", false)
	check("/api/v2/core/commands/search?operateNode=node1", false)
}
