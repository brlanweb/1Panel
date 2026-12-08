package service

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
)

// End to end through serve() against a fake engine, concurrently: auth,
// pick, forward, stream usage injection / filtering, call logs. Run with
// -race to cover the shared router state. The cache is preloaded so the
// test needs no database.
func TestComputeRouterServeConcurrent(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		if bytes.Contains(body, []byte(`"stream":true`)) {
			if !bytes.Contains(body, []byte(`"include_usage":true`)) {
				http.Error(w, "usage not requested", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}],\"usage\":null}\n\n")
			w.(http.Flusher).Flush()
			_, _ = io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":5,"+
				"\"completion_tokens_details\":{\"reasoning_tokens\":3}}}\n\ndata: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"hi"}}],"usage":{"prompt_tokens_details":{"cached_tokens":0},"prompt_tokens":7,"completion_tokens":5}}`)
	}))
	defer engine.Close()

	key := "sk-xp-e2e-test-key"
	r := &computeRouterSrv{rl: map[uint]*computeBucket{}, usage: map[uint]*computeUsage{}}
	conf := computeDefaultRouterConf()
	r.live.Store(&conf)
	var insts []model.ComputeInstance
	for i := uint(1); i <= 3; i++ {
		in := model.ComputeInstance{ServedName: "qwen", Endpoint: engine.URL, Status: model.ComputeInstRunning,
			RouteEnabled: true, Weight: 100}
		in.ID = 9000 + i
		insts = append(insts, in)
	}
	c := model.ComputeConsumer{Name: "e2e", Enabled: true}
	c.ID = 9001
	r.insts, r.keys, r.cacheAt = insts, map[uint]string{}, time.Now()
	r.consumers = map[string]model.ComputeConsumer{computeHashKey(key): c}
	computeRouterDirty.Store(false)
	r.triedAt.Store(time.Now().UnixMilli())

	computeCallLogs.mu.RLock()
	firstID := computeCallLogs.nextID
	computeCallLogs.mu.RUnlock()
	var wg sync.WaitGroup
	errs := make(chan string, 200)
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			stream := i%2 == 0
			body := fmt.Sprintf(`{"model":"qwen","stream":%v,"messages":[{"role":"user","content":"hi"}]}`, stream)
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+key)
			rec := httptest.NewRecorder()
			r.serve(rec, req)
			out := rec.Body.String()
			switch {
			case rec.Code != http.StatusOK:
				errs <- fmt.Sprintf("status %d: %s", rec.Code, out)
			case stream && strings.Contains(out, `"choices":[]`):
				errs <- "injected usage chunk leaked to the client: " + out
			case stream && !strings.HasSuffix(out, "data: [DONE]\n\n"):
				errs <- "stream truncated: " + out
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	if got := r.usage[c.ID]; got == nil || got.req != 200 || got.prompt != 200*7 || got.completion != 200*5 {
		t.Fatalf("usage %+v", got)
	}
	computeCallLogs.mu.RLock()
	defer computeCallLogs.mu.RUnlock()
	if n := computeCallLogs.nextID - firstID; n != 200 {
		t.Fatalf("call logs %d", n)
	}
	var streamTTFT int
	computeCallLogs.each(func(l *dto.ComputeCallLog) bool {
		if l.ID <= firstID {
			return false
		}
		if l.PromptTokens != 7 || l.CompletionTokens != 5 {
			t.Fatalf("log tokens %+v", *l)
		}
		if l.Stream && l.TTFTMs > 0 {
			streamTTFT++
		}
		if !l.Stream && l.TTFTMs != 0 {
			t.Fatalf("non stream ttft %+v", *l)
		}
		return true
	})
	if streamTTFT != 100 {
		t.Fatalf("stream ttft %d", streamTTFT)
	}
}
