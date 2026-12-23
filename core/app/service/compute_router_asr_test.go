package service

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
)

// computeTestWav builds 16 kHz 16 bit mono silence; dataLen is the length
// written to the header.
func computeTestWav(seconds int, dataLen uint32) []byte {
	var b bytes.Buffer
	pcm := make([]byte, 32000*seconds)
	b.WriteString("RIFF\x00\x00\x00\x00WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16)} {
		_ = binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("LIST\x03\x00\x00\x00abc\x00data") // odd chunk + padding
	_ = binary.Write(&b, binary.LittleEndian, dataLen)
	b.Write(pcm)
	return b.Bytes()
}

func TestComputeAudioSeconds(t *testing.T) {
	cases := []struct {
		name string
		file []byte
		want float64
	}{
		{"wav", computeTestWav(3, 96000), 3},
		{"wav streaming length", computeTestWav(3, 0xFFFFFFFF), 3},
		{"wav zero length", computeTestWav(3, 0), 3},
		{"mp3", append([]byte("ID3"), make([]byte, 31997)...), 2},
		{"m4a", append([]byte("\x00\x00\x00\x20ftypM4A "), make([]byte, 15988)...), 2},
		{"ogg", append([]byte("OggS"), make([]byte, 7996)...), 2},
		{"empty", nil, 0},
	}
	for _, c := range cases {
		body, ct := computeTestMultipart(t, map[string]string{"model": "asr"}, c.file)
		if got := computeASRUploadSeconds(ct, body); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	// Broken or truncated headers must neither panic nor divide by zero.
	wav := computeTestWav(1, 32000)
	for i := 0; i < 64; i++ {
		_ = computeAudioSeconds(wav[:i], int64(i))
	}
	if got := computeASRUploadSeconds("application/json", []byte(`{}`)); got != 0 {
		t.Errorf("json body: %v", got)
	}
}

func TestComputeASRResult(t *testing.T) {
	long := `{"text":"你好","segments":["` + strings.Repeat("x", computeASRCapture) + `"]}`
	cases := []struct {
		name, ct, body, text string
		seconds              float64
	}{
		{"json", "application/json", `{"text":"你好"}`, "你好", 0},
		{"verbose", "application/json", `{"duration":"8.5","text":"hi","segments":[{"text":"hi"}]}`, "hi", 8.5},
		{"usage seconds", "application/json", `{"text":"hi","usage":{"type":"duration","seconds":9}}`, "hi", 9},
		{"longer than the capture", "application/json", long, "你好", 0},
		{"openai stream", "text/event-stream", "data: {\"type\":\"transcript.text.delta\",\"delta\":\"你\"}\n\n" +
			"data: {\"type\":\"transcript.text.delta\",\"delta\":\"好\"}\n\ndata: {\"type\":\"transcript.text.done\",\"text\":\"你好\"}\n\ndata: [DONE]\n", "你好", 0},
		{"chat style stream", "text/event-stream", "data: {\"choices\":[{\"delta\":{\"content\":\"你\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"好\"}}]}\n", "你好", 0},
		{"srt", "text/plain", "1\n00:00:00,000 --> 00:00:01,000\n你好\n", "你好", 0},
		{"text", "text/plain", "你好\n", "你好", 0},
	}
	for _, c := range cases {
		s := &computeASRSniffer{on: true}
		for b := []byte(c.body); len(b) > 0; {
			n := min(len(b), 1000)
			s.feed(b[:n])
			b = b[n:]
		}
		if len(s.buf) > computeASRCapture {
			t.Errorf("%s: kept %d bytes", c.name, len(s.buf))
		}
		if text, sec := computeASRResult(s.buf, c.ct); text != c.text || sec != c.seconds {
			t.Errorf("%s: got %q %v", c.name, text, sec)
		}
	}
	if n := computeTextTokens("你好 world"); n != 4 {
		t.Errorf("mixed text: %d", n)
	}
	if n := computeTextTokens(""); n != 0 {
		t.Errorf("empty text: %d", n)
	}
}

func TestComputeRouterASRUsage(t *testing.T) {
	status, respType, respBody := 200, "", ""
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		w.Header().Set("Content-Type", respType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, respBody)
	}))
	defer up.Close()

	// Any counted token bans the caller, so estimates must not count.
	withGuard(t, newTestGuard(dto.ComputeGuardConfig{MaxTokens: 1, BanMinutes: 30}))
	saved := computeCallLogs
	t.Cleanup(func() { computeCallLogs = saved })

	key := "sk-xp-asr-usage"
	r := &computeRouterSrv{rl: map[uint]*computeBucket{}, usage: map[uint]*computeUsage{}}
	conf := computeDefaultRouterConf()
	r.live.Store(&conf)
	in := model.ComputeInstance{ServedName: "asr", UpstreamModel: "fun-asr", Endpoint: up.URL,
		Status: model.ComputeInstRunning, RouteEnabled: true, Weight: 100}
	in.ID = 9401
	c := model.ComputeConsumer{Name: "asr-usage", Enabled: true}
	c.ID = 9401
	r.insts, r.keys, r.cacheAt = []model.ComputeInstance{in}, map[uint]string{}, time.Now()
	r.consumers = map[string]model.ComputeConsumer{computeHashKey(key): c}
	computeRouterDirty.Store(false)
	r.triedAt.Store(time.Now().UnixMilli())

	var wantPrompt, wantCompletion int64
	for _, tc := range []struct {
		name, path, stream, respType, respBody string
		status                                 int
		prompt, completion                     int64
		estimated                              bool
	}{
		{"json", "/v1/audio/transcriptions", "false", "application/json", `{"text":"你好世界"}`, 200, 20, 4, true},
		{"stream", "/v1/audio/transcriptions", "true", "text/event-stream", "data: {\"type\":\"transcript.text.delta\",\"delta\":\"你好\"}\n\n", 200, 20, 2, true},
		{"translation", "/v1/audio/translations", "false", "application/json", `{"text":"good day"}`, 200, 20, 2, true},
		{"silence", "/v1/audio/transcriptions", "false", "application/json", `{"text":""}`, 200, 20, 0, true},
		{"failed", "/v1/audio/transcriptions", "false", "application/json", `{"text":"你好"}`, 400, 0, 0, false},
		// Last: a reported usage is kept as is and does count for the guard.
		{"reported", "/v1/audio/transcriptions", "false", "application/json", `{"text":"你好","usage":{"input_tokens":7,"output_tokens":3}}`, 200, 7, 3, false},
	} {
		status, respType, respBody = tc.status, tc.respType, tc.respBody
		computeCallLogs = newTestLogStore(16)
		body, ct := computeTestMultipart(t, map[string]string{"model": "asr", "stream": tc.stream}, computeTestWav(2, 64000))
		req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", ct)
		rec := httptest.NewRecorder()
		r.serve(rec, req)
		if rec.Code != tc.status || rec.Body.String() != tc.respBody {
			t.Fatalf("%s: response changed: %d %s", tc.name, rec.Code, rec.Body.String())
		}
		var logs []dto.ComputeCallLog
		computeCallLogs.each(func(l *dto.ComputeCallLog) bool { logs = append(logs, *l); return true })
		if len(logs) != 1 || logs[0].PromptTokens != tc.prompt || logs[0].CompletionTokens != tc.completion || logs[0].TokensEstimated != tc.estimated {
			t.Fatalf("%s: logs %+v", tc.name, logs)
		}
		wantPrompt += tc.prompt
		wantCompletion += tc.completion
		if u := r.usage[c.ID]; u == nil || u.prompt != wantPrompt || u.completion != wantCompletion {
			t.Fatalf("%s: consumer usage %+v", tc.name, u)
		}
		if blocked, reason := computeGuardCheck("", c.Name); blocked != (tc.name == "reported") {
			t.Fatalf("%s: guard blocked=%v %s", tc.name, blocked, reason)
		}
	}
}
