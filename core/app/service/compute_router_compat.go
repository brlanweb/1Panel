package service

import (
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/model"
)

// Client compatibility of the OpenAI compatible model router: what common
// SDKs and chat UIs (LobeHub, Open WebUI, Cherry Studio, NextChat, Dify,
// new-api channels, ...) expect besides the request routing itself.

// computeRequestKey accepts the credential the way the different clients
// send it: "Authorization: Bearer", a bare Authorization value, x-api-key
// (Anthropic style) and api-key (Azure style).
func computeRequestKey(req *http.Request) string {
	if v := strings.TrimSpace(req.Header.Get("Authorization")); v != "" {
		if len(v) > 7 && strings.EqualFold(v[:7], "bearer ") {
			return strings.TrimSpace(v[7:])
		}
		return v
	}
	for _, h := range []string{"x-api-key", "api-key"} {
		if v := strings.TrimSpace(req.Header.Get(h)); v != "" {
			return v
		}
	}
	return ""
}

// computeNormalizePath maps the paths of a client configured with the bare
// host (no /v1 suffix) onto the /v1 API: /models, /chat/completions, ...
func computeNormalizePath(p string) string {
	if p == "" || p == "/v1" || strings.HasPrefix(p, "/v1/") {
		return p
	}
	for _, prefix := range []string{"/models", "/chat/", "/completions", "/embeddings", "/audio/", "/images/",
		"/videos", "/rerank", "/responses", "/moderations", "/tasks", "/files"} {
		if p == prefix || strings.HasPrefix(p, prefix+"/") || (strings.HasSuffix(prefix, "/") && strings.HasPrefix(p, prefix)) {
			return "/v1" + p
		}
	}
	return p
}

// computeSetCORS lets browser based clients call the router directly. The
// API key is a bearer token, not a cookie: no credentials are allowed.
func computeSetCORS(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Origin") == "" {
		return
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
	if ask := req.Header.Get("Access-Control-Request-Headers"); ask != "" {
		h.Set("Access-Control-Allow-Headers", ask)
	} else {
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, x-api-key, api-key")
	}
	h.Set("Access-Control-Max-Age", "86400")
	h.Add("Vary", "Origin")
}

// computeVisibleModels lists the pool names a consumer may call, sorted.
func computeVisibleModels(insts []model.ComputeInstance, c model.ComputeConsumer) []string {
	seen := map[string]bool{}
	var names []string
	for _, in := range insts {
		if in.ServedName == "" || seen[in.ServedName] || !in.RouteEnabled || !computeModelAllowed(c, in.ServedName) {
			continue
		}
		seen[in.ServedName] = true
		names = append(names, in.ServedName)
	}
	sort.Strings(names)
	return names
}

var computeModelsCreated = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Unix()

// computeModelObject is a full OpenAI model object: strict clients require
// "created" alongside id / object / owned_by.
func computeModelObject(name string) map[string]interface{} {
	return map[string]interface{}{"id": name, "object": "model", "created": computeModelsCreated, "owned_by": "xpanel"}
}
