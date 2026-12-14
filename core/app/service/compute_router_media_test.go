package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/model"
)

func computeTestMultipart(t *testing.T, fields map[string]string, file []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "a.wav")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(file)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	_ = mw.Close()
	return buf.Bytes(), mw.FormDataContentType()
}

func TestComputeParseRequestMultipart(t *testing.T) {
	audio := append([]byte("RIFF"), bytes.Repeat([]byte{0, 0xff, '\r', '\n', '-', '-'}, 1000)...)
	body, ct := computeTestMultipart(t, map[string]string{"model": " Fun-ASR-Nano-2512 ", "stream": "true", "language": "zh"}, audio)
	head, out, injected := computeParseRequest(ct, body)
	if head.Model != "Fun-ASR-Nano-2512" || !head.Stream || injected || !bytes.Equal(out, body) {
		t.Fatalf("head %+v injected %v", head, injected)
	}
	// No boundary / broken body: no model, body untouched.
	if head, out, _ := computeParseRequest("multipart/form-data", body); head.Model != "" || !bytes.Equal(out, body) {
		t.Fatalf("no boundary: %+v", head)
	}
	// Form encoded.
	form := "model=wan-2.2&prompt=a+cat&stream=0"
	if head, out, _ := computeParseRequest("application/x-www-form-urlencoded; charset=utf-8", []byte(form)); head.Model != "wan-2.2" ||
		head.Stream || string(out) != form {
		t.Fatalf("form: %+v", head)
	}
	// JSON still goes through computeParseBody (usage injection), also
	// without a Content-Type header (old behaviour).
	for _, ct := range []string{"application/json", ""} {
		head, out, injected := computeParseRequest(ct, []byte(`{"model":"qwen","stream":true}`))
		if head.Model != "qwen" || !injected || !bytes.Contains(out, []byte(`"include_usage":true`)) {
			t.Fatalf("json %q: %+v %s", ct, head, out)
		}
	}
}

func TestComputeRewriteBodyMultipart(t *testing.T) {
	audio := bytes.Repeat([]byte{0, 1, 2, '\r', '\n'}, 5000)
	body, ct := computeTestMultipart(t, map[string]string{"model": "Fun-ASR-Nano-2512", "language": "zh"}, audio)
	same := model.ComputeInstance{ServedName: "Fun-ASR-Nano-2512"}
	if out := computeRewriteBody(body, ct, same); !bytes.Equal(out, body) {
		t.Fatal("no alias must keep the body byte for byte")
	}
	alias := model.ComputeInstance{ServedName: "Fun-ASR-Nano-2512", UpstreamModel: "fun-asr-nano"}
	out := computeRewriteBody(body, ct, alias)
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", bytes.NewReader(out))
	req.Header.Set("Content-Type", ct) // same boundary must still be valid
	if err := req.ParseMultipartForm(32 << 20); err != nil {
		t.Fatal(err)
	}
	if req.FormValue("model") != "fun-asr-nano" || req.FormValue("language") != "zh" {
		t.Fatalf("fields: %v", req.MultipartForm.Value)
	}
	f, fh, err := req.FormFile("file")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	if fh.Filename != "a.wav" || !bytes.Equal(got, audio) {
		t.Fatalf("file changed: %s %d/%d", fh.Filename, len(got), len(audio))
	}
	// Form and JSON.
	if out := computeRewriteBody([]byte("model=Fun-ASR-Nano-2512&x=1"), computeFormContentType, alias); !strings.Contains(string(out), "model=fun-asr-nano") ||
		!strings.Contains(string(out), "x=1") {
		t.Fatalf("form: %s", out)
	}
	if out := computeRewriteBody([]byte(`{"model":"Fun-ASR-Nano-2512"}`), "application/json", alias); string(out) != `{"model":"fun-asr-nano"}` {
		t.Fatalf("json: %s", out)
	}
	// Garbage stays garbage.
	if out := computeRewriteBody([]byte("--x\r\nbroken"), "multipart/form-data; boundary=x", alias); string(out) != "--x\r\nbroken" {
		t.Fatalf("broken: %q", out)
	}
}

func TestComputeTaskIDs(t *testing.T) {
	cases := map[string][]string{
		`{"id":"video_123","object":"video","status":"queued","model":"sora-2"}`:   {"video_123"},
		`{"task_id":"t-1","status":"PENDING"}`:                                     {"t-1"},
		`{"output":{"task_id":"dash-9","task_status":"PENDING"},"request_id":"r"}`: {"dash-9"},
		`{"code":0,"data":{"task_id":"k-1"}}`:                                      {"k-1"},
		`{"id":"chatcmpl-1","choices":[]}`:                                         nil,
		`{"created":1,"data":[{"url":"http://x"}]}`:                                nil,
		`not json`: nil,
	}
	for in, want := range cases {
		if got := computeTaskIDs([]byte(in)); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: got %v want %v", in, got, want)
		}
	}
	if computeTaskTracked("POST", "/v1/chat/completions", false) || computeTaskTracked("POST", "/v1/videos", true) ||
		computeTaskTracked("GET", "/v1/videos", false) || !computeTaskTracked("POST", "/v1/videos", false) ||
		!computeTaskTracked("POST", "/v1/images/generations", false) || computeTaskTracked("POST", "/v1/audio/transcriptions", false) {
		t.Fatal("tracked paths")
	}
}

func TestComputeTaskStoreLookup(t *testing.T) {
	s := &computeTaskStore{tasks: map[string]computeTask{}}
	s.remember([]byte(`{"id":"video_1","status":"queued"}`), 7, "wan", 1)
	if tk, ok := s.lookup("/v1/videos/video_1/content", url.Values{}, 1); !ok || tk.instID != 7 || tk.model != "wan" {
		t.Fatalf("path lookup %+v %v", tk, ok)
	}
	if _, ok := s.lookup("/v1/tasks", url.Values{"task_id": {"video_1"}}, 1); !ok {
		t.Fatal("query lookup")
	}
	if _, ok := s.lookup("/v1/videos/video_1", url.Values{}, 2); ok {
		t.Fatal("another caller must not reach the job")
	}
	s.tasks["old"] = computeTask{instID: 1, consumerID: 1, expires: time.Now().Add(-time.Second)}
	if _, ok := s.lookup("/v1/videos/old", url.Values{}, 1); ok {
		t.Fatal("expired job")
	}
}

// Against a real FunASR engine: COMPUTE_TEST_ASR=http://host:port
// [COMPUTE_TEST_ASR_MODEL=fun-asr-nano] ./service.test -test.run RealASR
func TestComputeRouterRealASR(t *testing.T) {
	ep := os.Getenv("COMPUTE_TEST_ASR")
	if ep == "" {
		t.Skip("COMPUTE_TEST_ASR not set")
	}
	upstream := os.Getenv("COMPUTE_TEST_ASR_MODEL")
	if upstream == "" {
		upstream = "fun-asr-nano"
	}
	key := "sk-xp-real-asr"
	r := &computeRouterSrv{rl: map[uint]*computeBucket{}, usage: map[uint]*computeUsage{}}
	conf := computeDefaultRouterConf()
	r.live.Store(&conf)
	in := model.ComputeInstance{ServedName: "Fun-ASR-Nano-2512", UpstreamModel: upstream, Endpoint: ep,
		Status: model.ComputeInstRunning, RouteEnabled: true, Weight: 100}
	in.ID = 9301
	c := model.ComputeConsumer{Name: "real", Enabled: true}
	c.ID = 9301
	r.insts, r.keys, r.cacheAt = []model.ComputeInstance{in}, map[uint]string{}, time.Now()
	r.consumers = map[string]model.ComputeConsumer{computeHashKey(key): c}
	computeRouterDirty.Store(false)
	r.triedAt.Store(time.Now().UnixMilli())
	// 1 s of 16 kHz mono silence.
	var wav bytes.Buffer
	pcm := make([]byte, 32000)
	le := func(v uint32, n int) {
		for i := 0; i < n; i++ {
			wav.WriteByte(byte(v >> (8 * i)))
		}
	}
	wav.WriteString("RIFF")
	le(uint32(36+len(pcm)), 4)
	wav.WriteString("WAVEfmt ")
	le(16, 4)
	le(1, 2)
	le(1, 2)
	le(16000, 4)
	le(32000, 4)
	le(2, 2)
	le(16, 2)
	wav.WriteString("data")
	le(uint32(len(pcm)), 4)
	wav.Write(pcm)
	body, ct := computeTestMultipart(t, map[string]string{"model": "Fun-ASR-Nano-2512"}, wav.Bytes())
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	r.serve(rec, req)
	t.Logf("status %d instance %s body %s", rec.Code, rec.Header().Get("X-Upstream-Instance"), rec.Body.String())
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"text"`) {
		t.Fatalf("real asr failed: %d %s", rec.Code, rec.Body.String())
	}
}

// End to end: an audio transcription through serve() reaches an engine
// serving the pool model under its own name, and a video job is created,
// polled and downloaded on the same instance.
func TestComputeRouterServeMedia(t *testing.T) {
	var asrHits atomic.Int32
	asr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if err := req.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if m := req.FormValue("model"); m != "fun-asr-nano" {
			http.Error(w, `{"detail":"Unknown model: `+m+`"}`, http.StatusBadRequest)
			return
		}
		if _, _, err := req.FormFile("file"); err != nil {
			http.Error(w, "no file", http.StatusBadRequest)
			return
		}
		asrHits.Add(1)
		_, _ = io.WriteString(w, `{"text":"ok"}`)
	}))
	defer asr.Close()

	newVideo := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case req.Method == http.MethodPost && req.URL.Path == "/v1/videos":
				_, _ = io.WriteString(w, `{"id":"video_`+name+`","object":"video","status":"queued"}`)
			case req.URL.Path == "/v1/videos/video_"+name:
				_, _ = io.WriteString(w, `{"id":"video_`+name+`","status":"completed"}`)
			case req.URL.Path == "/v1/videos/video_"+name+"/content":
				w.Header().Set("Content-Type", "video/mp4")
				_, _ = io.WriteString(w, "MP4-"+name)
			default:
				http.NotFound(w, req)
			}
		}))
	}
	v1, v2 := newVideo("a"), newVideo("b")
	defer v1.Close()
	defer v2.Close()

	key, other := "sk-xp-media-test", "sk-xp-media-other"
	r := &computeRouterSrv{rl: map[uint]*computeBucket{}, usage: map[uint]*computeUsage{}}
	conf := computeDefaultRouterConf()
	r.live.Store(&conf)
	mk := func(id uint, served, upstream, ep string) model.ComputeInstance {
		in := model.ComputeInstance{ServedName: served, UpstreamModel: upstream, Endpoint: ep, Status: model.ComputeInstRunning,
			RouteEnabled: true, Weight: 100}
		in.ID = id
		return in
	}
	c1 := model.ComputeConsumer{Name: "media", Enabled: true}
	c1.ID = 9101
	c2 := model.ComputeConsumer{Name: "other", Enabled: true}
	c2.ID = 9102
	r.insts = []model.ComputeInstance{mk(9201, "Fun-ASR-Nano-2512", "fun-asr-nano", asr.URL),
		mk(9202, "wan", "", v1.URL), mk(9203, "wan", "", v2.URL)}
	r.keys, r.cacheAt = map[uint]string{}, time.Now()
	r.consumers = map[string]model.ComputeConsumer{computeHashKey(key): c1, computeHashKey(other): c2}
	computeRouterDirty.Store(false)
	r.triedAt.Store(time.Now().UnixMilli())

	do := func(method, path, ct string, body []byte, k string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+k)
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		rec := httptest.NewRecorder()
		r.serve(rec, req)
		return rec
	}

	body, ct := computeTestMultipart(t, map[string]string{"model": "Fun-ASR-Nano-2512"}, []byte("RIFF....WAVE"))
	if rec := do(http.MethodPost, "/v1/audio/transcriptions", ct, body, key); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("transcription %d: %s", rec.Code, rec.Body.String())
	}
	if asrHits.Load() != 1 {
		t.Fatal("asr engine not reached")
	}

	for i := 0; i < 20; i++ {
		rec := do(http.MethodPost, "/v1/videos", "application/json", []byte(`{"model":"wan","prompt":"a cat"}`), key)
		var created struct{ ID string }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &created) != nil {
			t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
		}
		name := strings.TrimPrefix(created.ID, "video_")
		if rec := do(http.MethodGet, "/v1/videos/"+created.ID, "", nil, key); rec.Code != 200 || !strings.Contains(rec.Body.String(), "completed") {
			t.Fatalf("poll %s %d: %s", created.ID, rec.Code, rec.Body.String())
		}
		if rec := do(http.MethodGet, "/v1/videos/"+created.ID+"/content", "", nil, key); rec.Code != 200 || rec.Body.String() != "MP4-"+name {
			t.Fatalf("content %s %d: %s", created.ID, rec.Code, rec.Body.String())
		}
	}
	// Another caller cannot reach the job by id.
	if rec := do(http.MethodGet, "/v1/videos/video_a", "", nil, other); rec.Code != http.StatusBadRequest {
		t.Fatalf("foreign poll %d: %s", rec.Code, rec.Body.String())
	}
}
