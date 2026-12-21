package router

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/model"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/init/validator"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Exercises the real gin routes with the exact JSON the guard page posts.
func TestGuardHTTPEnableSave(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "g.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Setting{}, &model.App{}, &model.AppInstall{}, &model.Website{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldLog := global.DB, global.LOG
	global.DB = db
	global.LOG = logrus.New()
	global.LOG.SetOutput(io.Discard)
	t.Cleanup(func() { global.DB, global.LOG = oldDB, oldLog })
	validator.Init()

	gin.SetMode(gin.TestMode)
	r := gin.New()
	(&WebsiteRouter{}).InitRouter(r.Group("/api/v2"))

	do := func(method, path, body string) map[string]any {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		t.Logf("%s %s -> http %d body %s", method, path, w.Code, w.Body.String())
		if w.Code != http.StatusOK {
			t.Fatalf("http status %d", w.Code)
		}
		return out
	}

	got := do("GET", "/api/v2/websites/guard", "")
	if code, _ := got["code"].(float64); code != 200 {
		t.Fatalf("GET guard code=%v", got["code"])
	}
	// payload exactly as guard.vue builds it after toggling the switch on
	body := `{"enable":true,"window":600,"maxProbe":8,"maxAttack":3,"maxNotFound":60,"maxRequests":0,"banMinutes":1440,"whitelist":[],"keywords":[]}`
	res := do("POST", "/api/v2/websites/guard/update", body)
	if code, _ := res["code"].(float64); code != 200 {
		t.Fatalf("update rejected: %v", res)
	}
	got = do("GET", "/api/v2/websites/guard", "")
	cfg := got["data"].(map[string]any)["config"].(map[string]any)
	if cfg["enable"] != true {
		t.Fatalf("enable not persisted: %v", cfg)
	}
}
