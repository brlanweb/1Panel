package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/model"
)

func TestComputeRequestKey(t *testing.T) {
	cases := []struct{ header, value, want string }{
		{"Authorization", "Bearer sk-1", "sk-1"},
		{"Authorization", "bearer  sk-2 ", "sk-2"},
		{"Authorization", "sk-3", "sk-3"},
		{"x-api-key", "sk-4", "sk-4"},
		{"api-key", "sk-5", "sk-5"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
		req.Header.Set(c.header, c.value)
		if got := computeRequestKey(req); got != c.want {
			t.Fatalf("%s=%q: got %q want %q", c.header, c.value, got, c.want)
		}
	}
	if got := computeRequestKey(httptest.NewRequest(http.MethodGet, "/v1/models", nil)); got != "" {
		t.Fatalf("no key: %q", got)
	}
}

func TestComputeNormalizePath(t *testing.T) {
	cases := map[string]string{
		"/models":                   "/v1/models",
		"/models/qwen":              "/v1/models/qwen",
		"/chat/completions":         "/v1/chat/completions",
		"/completions":              "/v1/completions",
		"/embeddings":               "/v1/embeddings",
		"/audio/transcriptions":     "/v1/audio/transcriptions",
		"/images/generations":       "/v1/images/generations",
		"/videos":                   "/v1/videos",
		"/videos/v-1/content":       "/v1/videos/v-1/content",
		"/v1/models":                "/v1/models",
		"/v1/chat/completions":      "/v1/chat/completions",
		"/healthz":                  "/healthz",
		"/modelsx":                  "/modelsx",
		"/api/v1/services/aigc/xyz": "/api/v1/services/aigc/xyz",
	}
	for in, want := range cases {
		if got := computeNormalizePath(in); got != want {
			t.Fatalf("%s: got %s want %s", in, got, want)
		}
	}
}

// The model list must be reachable the ways the common clients ask for it.
func TestComputeRouterModelsCompat(t *testing.T) {
	r := &computeRouterSrv{rl: map[uint]*computeBucket{}, usage: map[uint]*computeUsage{}}
	conf := computeDefaultRouterConf()
	r.live.Store(&conf)
	key := "sk-compat-test"
	insts := []model.ComputeInstance{
		{ServedName: "qwen", RouteEnabled: true},
		{ServedName: "Fun-ASR-Nano-2512", RouteEnabled: true},
		{ServedName: "qwen", RouteEnabled: true},
		{ServedName: "hidden", RouteEnabled: false},
	}
	c := model.ComputeConsumer{Name: "compat", Enabled: true}
	c.ID = 9101
	r.insts, r.keys, r.cacheAt = insts, map[uint]string{}, time.Now()
	r.consumers = map[string]model.ComputeConsumer{computeHashKey(key): c}
	computeRouterDirty.Store(false)
	r.triedAt.Store(time.Now().UnixMilli())

	list := func(path string, hdr map[string]string) (int, []string, http.Header) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		r.serve(rec, req)
		var out struct {
			Object string                   `json:"object"`
			Data   []map[string]interface{} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		var ids []string
		for _, m := range out.Data {
			ids = append(ids, m["id"].(string))
			if _, ok := m["created"]; !ok {
				t.Fatalf("model object without created: %v", m)
			}
		}
		return rec.Code, ids, rec.Header()
	}
	for _, tc := range []struct {
		path string
		hdr  map[string]string
	}{
		{"/v1/models", map[string]string{"Authorization": "Bearer " + key}},
		{"/models", map[string]string{"Authorization": "Bearer " + key}},
		{"/v1/models", map[string]string{"x-api-key": key}},
		{"/v1/models", map[string]string{"api-key": key}},
		{"/v1/models", map[string]string{"Authorization": key}},
	} {
		code, ids, _ := list(tc.path, tc.hdr)
		if code != http.StatusOK || len(ids) != 2 || ids[0] != "Fun-ASR-Nano-2512" || ids[1] != "qwen" {
			t.Fatalf("%s %v: %d %v", tc.path, tc.hdr, code, ids)
		}
	}
	// Browser: preflight without credentials, then CORS headers on the GET.
	pre := httptest.NewRequest(http.MethodOptions, "/v1/models", nil)
	pre.Header.Set("Origin", "https://chat.example.com")
	pre.Header.Set("Access-Control-Request-Method", "GET")
	pre.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	rec := httptest.NewRecorder()
	r.serve(rec, pre)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "*" ||
		rec.Header().Get("Access-Control-Allow-Headers") != "authorization,content-type" {
		t.Fatalf("preflight: %d %v", rec.Code, rec.Header())
	}
	_, _, h := list("/v1/models", map[string]string{"Authorization": "Bearer " + key, "Origin": "https://chat.example.com"})
	if h.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("cors on GET: %v", h)
	}
	// Bad key still rejected, empty list is [] not null.
	if code, _, _ := list("/v1/models", map[string]string{"Authorization": "Bearer nope"}); code != http.StatusUnauthorized {
		t.Fatalf("bad key: %d", code)
	}
	r.insts = nil
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	rec = httptest.NewRecorder()
	r.serve(rec, req)
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil || string(raw["data"]) != "[]" {
		t.Fatalf("empty list: %s", rec.Body.String())
	}
	// Retrieve a single model.
	r.insts = insts
	for path, want := range map[string]int{"/v1/models/qwen": 200, "/models/qwen": 200, "/v1/models/hidden": 404, "/v1/models/none": 404} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		r.serve(rec, req)
		if rec.Code != want {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}
