package service

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"
	"unicode"
)

// Token estimation for speech to text.
//
// Many ASR engines answer without a "usage" object, which left their token
// statistics at 0. For successful transcription / translation calls without
// a reported usage the router estimates it from data it already holds: the
// audio duration (input) and the transcript (output). Nothing is decoded
// and no model is called. A usage reported by the engine always wins.

const (
	// computeASRTokensPerSecond: input tokens counted per second of audio.
	computeASRTokensPerSecond = 10
	// computeASRCapture bounds the part of a response kept for estimation.
	computeASRCapture = 1 << 20
	// computeASRHead: leading bytes of the audio file searched for a header.
	computeASRHead = 64 << 10
	// computeASRWavRate: bytes per second of 16 kHz 16 bit mono PCM.
	computeASRWavRate = 32000
)

func computeASRTracked(method, path string) bool {
	if method != "POST" {
		return false
	}
	path = strings.TrimRight(path, "/")
	return path == "/v1/audio/transcriptions" || path == "/v1/audio/translations"
}

// computeASRSniffer keeps the start of a transcription response.
type computeASRSniffer struct {
	on  bool
	buf []byte
}

func (s *computeASRSniffer) feed(b []byte) {
	if !s.on {
		return
	}
	if room := computeASRCapture - len(s.buf); len(b) > room {
		b = b[:room]
	}
	s.buf = append(s.buf, b...)
}

// estimate returns the input and output tokens of a finished call.
func (s *computeASRSniffer) estimate(reqType string, reqBody []byte, respType, respEncoding string) (int64, int64) {
	var text string
	var seconds float64
	// A compressed response is passed through as is and cannot be read here.
	if respEncoding == "" || strings.EqualFold(respEncoding, "identity") {
		text, seconds = computeASRResult(s.buf, respType)
	}
	if seconds <= 0 {
		seconds = computeASRUploadSeconds(reqType, reqBody)
	}
	return int64(math.Ceil(seconds * computeASRTokensPerSecond)), computeTextTokens(text)
}

type computeASREvent struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Delta    string          `json:"delta"`
	Duration json.RawMessage `json:"duration"`
	Usage    struct {
		Seconds float64 `json:"seconds"`
	} `json:"usage"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

func (e *computeASREvent) seconds() float64 {
	if e.Usage.Seconds > 0 {
		return e.Usage.Seconds
	}
	return computeASRSeconds(e.Duration)
}

// computeASRSeconds reads a duration sent as a number or as a string.
func computeASRSeconds(raw json.RawMessage) float64 {
	v, err := strconv.ParseFloat(strings.Trim(string(raw), `"`), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

// computeASRResult extracts the transcript and, when reported, the audio
// duration from a JSON, SSE, SRT / VTT or plain text response.
func computeASRResult(body []byte, contentType string) (string, float64) {
	body = bytes.TrimSpace(body)
	mt, _, _ := mime.ParseMediaType(contentType)
	switch {
	case mt == "text/event-stream" || bytes.HasPrefix(body, []byte("data:")):
		return computeASRStream(body)
	case bytes.HasPrefix(body, []byte("{")):
		return computeASRObject(body)
	}
	var out strings.Builder
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		// Subtitle markup is not part of the transcript.
		if _, err := strconv.Atoi(line); err == nil || line == "WEBVTT" || strings.Contains(line, "-->") {
			continue
		}
		out.WriteString(line)
	}
	return out.String(), 0
}

// computeASRObject walks the top level keys one by one, so a transcript
// ahead of the cut is still found in a response longer than the capture.
func computeASRObject(body []byte) (string, float64) {
	var ev computeASREvent
	dec := json.NewDecoder(bytes.NewReader(body))
	if _, err := dec.Token(); err != nil {
		return "", 0
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			break
		}
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			break
		}
		switch key {
		case "text":
			_ = json.Unmarshal(raw, &ev.Text)
		case "duration":
			ev.Duration = raw
		case "usage":
			_ = json.Unmarshal(raw, &ev.Usage)
		}
	}
	return ev.Text, ev.seconds()
}

func computeASRStream(body []byte) (string, float64) {
	var out strings.Builder
	var seconds float64
	for _, line := range bytes.Split(body, []byte("\n")) {
		data, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:"))
		if !ok {
			continue
		}
		var ev computeASREvent
		_ = json.Unmarshal(data, &ev) // [DONE] and cut events stay empty
		if v := ev.seconds(); v > 0 {
			seconds = v
		}
		switch ev.Type {
		case "transcript.text.done":
			// Repeats the whole transcript sent as deltas before.
			if ev.Text != "" {
				out.Reset()
				out.WriteString(ev.Text)
			}
		case "transcript.text.delta":
			out.WriteString(ev.Delta)
		case "":
			out.WriteString(ev.Text)
			for _, c := range ev.Choices {
				out.WriteString(c.Delta.Content)
			}
		}
	}
	return out.String(), seconds
}

// computeASRUploadSeconds returns the duration of the uploaded audio file.
func computeASRUploadSeconds(contentType string, body []byte) float64 {
	mt, params, _ := mime.ParseMediaType(contentType)
	if mt != computeMultipartContentType || params["boundary"] == "" {
		return 0
	}
	mr := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		p, err := mr.NextRawPart()
		if err != nil {
			return 0
		}
		if p.FileName() == "" {
			_ = p.Close()
			continue
		}
		head, _ := io.ReadAll(io.LimitReader(p, computeASRHead))
		rest, _ := io.Copy(io.Discard, p)
		_ = p.Close()
		return computeAudioSeconds(head, int64(len(head))+rest)
	}
}

// computeAudioSeconds is exact for WAV files with a valid header. Other
// formats are derived from the file size and a typical speech bitrate.
func computeAudioSeconds(head []byte, size int64) float64 {
	rate := int64(16000) // MP3 and unknown: 128 kbit/s
	switch {
	case len(head) >= 12 && string(head[:4]) == "RIFF" && string(head[8:12]) == "WAVE":
		if v, ok := computeWavSeconds(head, size); ok {
			return v
		}
		rate = computeASRWavRate
	case bytes.HasPrefix(head, []byte("fLaC")):
		rate = 32000
	case bytes.HasPrefix(head, []byte("OggS")), bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		rate = 4000 // Opus in Ogg / WebM: 32 kbit/s
	case len(head) >= 8 && string(head[4:8]) == "ftyp":
		rate = 8000 // AAC in MP4 / M4A: 64 kbit/s
	}
	return float64(size) / float64(rate)
}

func computeWavSeconds(head []byte, size int64) (float64, bool) {
	var rate int64
	for off := int64(12); off+8 <= int64(len(head)); {
		id := string(head[off : off+4])
		n := int64(binary.LittleEndian.Uint32(head[off+4:]))
		off += 8
		switch id {
		case "fmt ":
			if off+12 > int64(len(head)) {
				return 0, false
			}
			rate = int64(binary.LittleEndian.Uint32(head[off+8:]))
		case "data":
			if rate < 1000 {
				return 0, false
			}
			// Streaming writers leave the length at 0 or 0xFFFFFFFF.
			if left := size - off; n == 0 || n > left {
				n = left
			}
			return float64(n) / float64(rate), true
		}
		off += n + n%2
	}
	return 0, false
}

// computeTextTokens estimates tokens of a text: one per CJK character, one
// per four other characters.
func computeTextTokens(text string) int64 {
	var cjk, other int64
	for _, c := range strings.TrimSpace(text) {
		if unicode.In(c, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			cjk++
		} else {
			other++
		}
	}
	return cjk + (other+3)/4
}
