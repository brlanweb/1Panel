package service

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/model"
)

// Multimodal support of the model router.
//
// Besides JSON (chat, completions, embeddings, images/generations,
// audio/speech, vision chat with image_url parts) the OpenAI API sends
// some requests as multipart/form-data — audio/transcriptions,
// audio/translations, images/edits, images/variations, videos with an
// input_reference — or as a form. The router reads "model" from these
// bodies and rewrites it for engines that serve the model under another
// name, exactly like it does for JSON.
//
// Async jobs (video generation, background responses, task style image /
// video APIs) are created by one POST and then polled / downloaded with
// GET /v1/<resource>/<id>[/content] requests that carry no model. The
// router remembers which instance created a job and sends the follow-up
// requests of the same caller to that instance: the job only exists there.

const (
	computeFormContentType      = "application/x-www-form-urlencoded"
	computeMultipartContentType = "multipart/form-data"
	// computeTaskCapture: the first bytes of a non streamed response kept
	// to find a job id. Job objects are small; a larger body is not one.
	computeTaskCapture = 64 << 10
	computeTaskTTL     = 24 * time.Hour
	computeTaskMax     = 100000
)

// computeParseRequest reads model / stream from a request body of any
// supported content type. JSON keeps the stream usage injection of
// computeParseBody; multipart and form bodies are forwarded unchanged.
func computeParseRequest(contentType string, body []byte) (computeReqHead, []byte, bool) {
	mt, params, _ := mime.ParseMediaType(contentType)
	switch mt {
	case computeMultipartContentType:
		return computeParseMultipart(body, params["boundary"]), body, false
	case computeFormContentType:
		vals, err := url.ParseQuery(string(body))
		if err != nil {
			return computeReqHead{}, body, false
		}
		return computeReqHead{Model: strings.TrimSpace(vals.Get("model")), Stream: computeFormBool(vals.Get("stream"))}, body, false
	}
	return computeParseBody(body)
}

func computeFormBool(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "true" || v == "1"
}

// computeParseMultipart reads the "model" and "stream" fields. File parts
// are skipped without being decoded.
func computeParseMultipart(body []byte, boundary string) computeReqHead {
	var head computeReqHead
	if boundary == "" {
		return head
	}
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		p, err := mr.NextRawPart()
		if err != nil {
			return head
		}
		if p.FileName() == "" {
			switch p.FormName() {
			case "model":
				b, _ := io.ReadAll(io.LimitReader(p, 1024))
				head.Model = strings.TrimSpace(string(b))
			case "stream":
				b, _ := io.ReadAll(io.LimitReader(p, 16))
				head.Stream = computeFormBool(string(b))
			}
		}
		_ = p.Close()
	}
}

// computeRewriteBody replaces the model of a request body, whatever its
// content type, with the name the instance's engine serves.
func computeRewriteBody(body []byte, contentType string, in model.ComputeInstance) []byte {
	upstream := computeUpstreamModel(in)
	if upstream == in.ServedName || len(body) == 0 {
		return body
	}
	mt, params, _ := mime.ParseMediaType(contentType)
	switch mt {
	case computeMultipartContentType:
		return computeRewriteMultipart(body, params["boundary"], upstream)
	case computeFormContentType:
		vals, err := url.ParseQuery(string(body))
		if err != nil || !vals.Has("model") {
			return body
		}
		vals.Set("model", upstream)
		return []byte(vals.Encode())
	}
	return computeRewriteModel(body, in)
}

// computeRewriteMultipart re-encodes the body with the same boundary (the
// Content-Type header stays valid) and every part copied raw, only the
// value of the "model" field replaced. On any parse error the original
// body is returned.
func computeRewriteMultipart(body []byte, boundary, upstream string) []byte {
	if boundary == "" {
		return body
	}
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	var out bytes.Buffer
	out.Grow(len(body) + len(upstream))
	mw := multipart.NewWriter(&out)
	if mw.SetBoundary(boundary) != nil {
		return body
	}
	found := false
	for {
		p, err := mr.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return body
		}
		h := make(textproto.MIMEHeader, len(p.Header))
		for k, v := range p.Header {
			h[k] = append([]string(nil), v...)
		}
		w, err := mw.CreatePart(h)
		if err != nil {
			return body
		}
		if p.FileName() == "" && p.FormName() == "model" {
			found = true
			_, err = io.WriteString(w, upstream)
		} else {
			_, err = io.Copy(w, p)
		}
		_ = p.Close()
		if err != nil {
			return body
		}
	}
	if !found || mw.Close() != nil {
		return body
	}
	return out.Bytes()
}

// ---- async job affinity ------------------------------------------------

// computeTaskSkip: request paths whose responses are never job objects.
// They are the hot paths, so their responses are not inspected at all.
var computeTaskSkip = []string{"/v1/chat/", "/v1/completions", "/v1/embeddings", "/v1/rerank", "/v1/score",
	"/v1/audio/", "/v1/tokenize", "/v1/detokenize", "/v1/moderations", "/v1/messages"}

// computeTaskTracked tells whether the response of a request may create
// an async job: a non streamed POST outside the hot paths.
func computeTaskTracked(method, path string, stream bool) bool {
	if method != "POST" || stream {
		return false
	}
	for _, p := range computeTaskSkip {
		if strings.HasPrefix(path, p) {
			return false
		}
	}
	return true
}

type computeTask struct {
	instID     uint
	model      string
	consumerID uint
	expires    time.Time
}

type computeTaskStore struct {
	mu    sync.Mutex
	tasks map[string]computeTask
	prune time.Time
}

var computeTasks = &computeTaskStore{tasks: map[string]computeTask{}}

// computeTaskIDs finds the job ids of a creation response: "task_id",
// or "id" next to a "status" (OpenAI videos / background responses), at
// the top level or inside "data" / "output" (task style APIs). Plain
// results such as chat or image objects carry no status and are ignored.
func computeTaskIDs(body []byte) []string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil {
		return nil
	}
	ids := computeTaskIDsOf(obj)
	for _, k := range []string{"data", "output"} {
		var inner map[string]json.RawMessage
		if raw, ok := obj[k]; ok && json.Unmarshal(raw, &inner) == nil {
			ids = append(ids, computeTaskIDsOf(inner)...)
		}
	}
	return ids
}

func computeTaskIDsOf(obj map[string]json.RawMessage) []string {
	var ids []string
	str := func(k string) string {
		var s string
		if raw, ok := obj[k]; ok && json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s)
		}
		return ""
	}
	if s := str("task_id"); s != "" {
		ids = append(ids, s)
	}
	if _, ok := obj["status"]; ok {
		if s := str("id"); s != "" {
			ids = append(ids, s)
		}
	}
	return ids
}

func (s *computeTaskStore) remember(body []byte, instID uint, modelName string, consumerID uint) {
	ids := computeTaskIDs(body)
	if len(ids) == 0 {
		return
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Sub(s.prune) > time.Minute || len(s.tasks) >= computeTaskMax {
		s.prune = now
		for k, t := range s.tasks {
			if now.After(t.expires) {
				delete(s.tasks, k)
			}
		}
		// Still full: drop arbitrary entries rather than grow without bound.
		for k := range s.tasks {
			if len(s.tasks) < computeTaskMax {
				break
			}
			delete(s.tasks, k)
		}
	}
	for _, id := range ids {
		s.tasks[id] = computeTask{instID: instID, model: modelName, consumerID: consumerID, expires: now.Add(computeTaskTTL)}
	}
}

// lookup finds a job of the caller named in the path (any segment after
// /v1/, e.g. /v1/videos/{id}/content) or in a task_id / id query value.
func (s *computeTaskStore) lookup(path string, query url.Values, consumerID uint) (computeTask, bool) {
	var keys []string
	for _, seg := range strings.Split(strings.TrimPrefix(path, "/v1/"), "/") {
		if seg != "" {
			keys = append(keys, seg)
		}
	}
	for _, k := range []string{"task_id", "id"} {
		if v := query.Get(k); v != "" {
			keys = append(keys, v)
		}
	}
	if len(keys) == 0 {
		return computeTask{}, false
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(keys) - 1; i >= 0; i-- {
		t, ok := s.tasks[keys[i]]
		if !ok || now.After(t.expires) {
			continue
		}
		// A job id is not a credential: only its creator may reach it.
		if t.consumerID != consumerID {
			continue
		}
		return t, true
	}
	return computeTask{}, false
}

// computeTaskSniffer keeps the start of a response to find job ids.
type computeTaskSniffer struct {
	on       bool
	buf      []byte
	overflow bool
}

func (s *computeTaskSniffer) feed(b []byte) {
	if !s.on || s.overflow {
		return
	}
	if len(s.buf)+len(b) > computeTaskCapture {
		s.overflow, s.buf = true, nil
		return
	}
	s.buf = append(s.buf, b...)
}

// pickByID returns the cached instance a job is pinned to, as long as it
// still serves the model and is not drained or stopped.
func (r *computeRouterSrv) pickByID(id uint, modelName string) (model.ComputeInstance, bool) {
	r.cacheMu.RLock()
	defer r.cacheMu.RUnlock()
	for i := range r.insts {
		in := r.insts[i]
		if in.ID != id {
			continue
		}
		if in.ServedName != modelName || in.Status == model.ComputeInstStopped {
			return model.ComputeInstance{}, false
		}
		return in, true
	}
	return model.ComputeInstance{}, false
}
