// Package cloud189 是天翼云盘（cloud.189.cn）个人云的 Go 客户端，
// 模拟 Web/PC 端登录，支持列目录、建目录、上传、下载、删除、重命名。
package cloud189

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	webURL    = "https://cloud.189.cn"
	authURL   = "https://open.e.189.cn"
	apiURL    = "https://api.cloud.189.cn"
	uploadURL = "https://upload.cloud.189.cn"

	appID       = "8025431004"
	clientType  = "10020"
	returnURL   = "https://m.cloud.189.cn/zhuanti/2020/loginErrorPc/index.html"
	accountType = "02"
	pcClient    = "TELEPC"
	pcVersion   = "6.2"
	channelID   = "web_cloud.189.cn"

	defaultUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"

	// RootFolderID 个人云根目录 ID。
	RootFolderID = "-11"
)

// Session 是登录后获得的凭据，可持久化以避免频繁登录触发验证码。
type Session struct {
	LoginName     string `json:"loginName"`
	SessionKey    string `json:"sessionKey"`
	SessionSecret string `json:"sessionSecret"`
	AccessToken   string `json:"accessToken"`
	RefreshToken  string `json:"refreshToken"`
}

// CaptchaFunc 当登录需要图形验证码时被调用，入参为验证码图片（PNG/JPEG 字节），返回识别结果。
type CaptchaFunc func(ctx context.Context, image []byte) (string, error)

// Config 客户端配置。
type Config struct {
	Username string
	Password string
	// SessionFile 若设置，登录态会自动读写到该 JSON 文件。
	SessionFile string
	// Captcha 可选，需要图形验证码时调用；未设置则直接报错。
	Captcha CaptchaFunc
	// HTTPClient 可选，自定义底层 http.Client（注意需要 CookieJar）。
	HTTPClient *http.Client
	// SliceSize 上传分片大小，默认 10MB。
	SliceSize int64
	// OnSession 可选：登录/刷新得到新会话后回调（包括请求中因会话失效自动重登），便于调用方持久化。
	OnSession func(*Session)
}

// Client 天翼云盘客户端，并发安全。
type Client struct {
	cfg  Config
	http *http.Client

	mu      sync.RWMutex
	session *Session
	// authMu 串行化自动重登，避免并发请求同时触发多次登录。
	authMu sync.Mutex

	// pending 是等待人工输入验证码的登录（见 LoginWithCaptcha）。
	pendMu  sync.Mutex
	pending *pendingLogin
}

// New 创建客户端（不会立即登录）。
func New(cfg Config) *Client {
	hc := cfg.HTTPClient
	if hc == nil {
		jar, _ := cookiejar.New(nil)
		hc = &http.Client{Jar: jar, Timeout: 0}
	}
	if cfg.SliceSize <= 0 {
		cfg.SliceSize = 10 * 1024 * 1024
	}
	return &Client{cfg: cfg, http: hc}
}

// Session 返回当前会话副本。
func (c *Client) Session() *Session {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.session == nil {
		return nil
	}
	s := *c.session
	return &s
}

// SetSession 直接注入已有会话（例如从数据库加载）。
func (c *Client) SetSession(s *Session) {
	c.mu.Lock()
	c.session = s
	c.mu.Unlock()
}

// EnsureLogin 优先使用会话文件 → accessToken 刷新 → 账号密码登录。
func (c *Client) EnsureLogin(ctx context.Context) error {
	if c.Session() == nil && c.cfg.SessionFile != "" {
		if b, err := os.ReadFile(c.cfg.SessionFile); err == nil {
			var s Session
			if json.Unmarshal(b, &s) == nil && s.SessionKey != "" {
				c.SetSession(&s)
			}
		}
	}
	if s := c.Session(); s != nil {
		if _, err := c.userInfo(ctx); err == nil {
			return nil
		}
		if s.AccessToken != "" {
			if err := c.RefreshSession(ctx); err == nil {
				return nil
			}
		}
	}
	return c.Login(ctx)
}

func (c *Client) saveSession() {
	s := c.Session()
	if s == nil {
		return
	}
	if c.cfg.SessionFile != "" {
		b, _ := json.MarshalIndent(s, "", "  ")
		_ = os.WriteFile(c.cfg.SessionFile, b, 0o600)
	}
	if c.cfg.OnSession != nil {
		c.cfg.OnSession(s)
	}
}

func (c *Client) sessionKey() string {
	if s := c.Session(); s != nil {
		return s.SessionKey
	}
	return ""
}

func clientSuffix() url.Values {
	v := url.Values{}
	v.Set("clientType", pcClient)
	v.Set("version", pcVersion)
	v.Set("channelId", channelID)
	v.Set("rand", fmt.Sprintf("%d_%d", rand.Int63n(1e5), rand.Int63n(1e10)))
	return v
}

// APIError 接口业务错误。
type APIError struct {
	Code string
	Msg  string
	Raw  string
}

func (e *APIError) Error() string { return fmt.Sprintf("cloud189: [%s] %s", e.Code, e.Msg) }

// IsSessionError 判断是否为登录态失效。
func IsSessionError(err error) bool {
	var ae *APIError
	if errors.As(err, &ae) {
		switch ae.Code {
		case "InvalidSessionKey", "UserInvalidOpenToken", "InvalidAccessToken", "InvalidSignature":
			return true
		}
	}
	return false
}

// checkErr 兼容天翼云盘多种错误返回格式。
func checkErr(body []byte) error {
	var e struct {
		ResCode    any    `json:"res_code"`
		ResMessage string `json:"res_message"`
		Code       any    `json:"code"`
		Msg        string `json:"msg"`
		Message    string `json:"message"`
		ErrorCode  string `json:"errorCode"`
		ErrorMsg   string `json:"errorMsg"`
		Error      string `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil {
		return nil
	}
	raw := string(body)
	if len(raw) > 500 {
		raw = raw[:500]
	}
	if e.ErrorCode != "" {
		return &APIError{Code: e.ErrorCode, Msg: e.ErrorMsg, Raw: raw}
	}
	if e.Error != "" {
		return &APIError{Code: e.Error, Msg: e.Message, Raw: raw}
	}
	switch v := e.ResCode.(type) {
	case float64:
		if v != 0 {
			return &APIError{Code: fmt.Sprint(v), Msg: e.ResMessage, Raw: raw}
		}
	case string:
		if v != "" && v != "0" {
			return &APIError{Code: v, Msg: e.ResMessage, Raw: raw}
		}
	}
	if s, ok := e.Code.(string); ok && s != "" && s != "SUCCESS" {
		return &APIError{Code: s, Msg: e.Msg + e.Message, Raw: raw}
	}
	return nil
}

// signedRequest 发起带 SessionKey/Signature 的请求。
// encParams 非空时会以 AES 加密后作为 params 查询参数（upload 接口使用）。
func (c *Client) signedRequest(ctx context.Context, method, fullURL string, query url.Values,
	encParams url.Values, form url.Values, out any) error {
	s := c.Session()
	if s == nil {
		return errors.New("cloud189: 未登录")
	}
	if query == nil {
		query = url.Values{}
	}
	for k, v := range clientSuffix() {
		query[k] = v
	}
	var paramsHex string
	if len(encParams) > 0 {
		var parts []string
		for k, v := range encParams {
			parts = append(parts, k+"="+v[0])
		}
		var err error
		paramsHex, err = aesECBEncryptHex(strings.Join(parts, "&"), s.SessionSecret)
		if err != nil {
			return err
		}
		query.Set("params", paramsHex)
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL+"?"+query.Encode(), body)
	if err != nil {
		return err
	}
	date := httpDate()
	req.Header.Set("Accept", "application/json;charset=UTF-8")
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Referer", webURL)
	req.Header.Set("Date", date)
	req.Header.Set("SessionKey", s.SessionKey)
	req.Header.Set("X-Request-ID", uuid4())
	req.Header.Set("Signature", signature(s.SessionSecret, s.SessionKey, method, fullURL, date, paramsHex))
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if err := checkErr(b); err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return &APIError{Code: fmt.Sprint(resp.StatusCode), Msg: string(b)}
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return fmt.Errorf("cloud189: 解析响应失败: %w, body=%s", err, truncate(string(b), 300))
		}
	}
	return nil
}

// call 带一次会话失效自动重登的请求封装。
func (c *Client) call(ctx context.Context, method, fullURL string, query, encParams, form url.Values, out any) error {
	stale := c.sessionKey()
	err := c.signedRequest(ctx, method, fullURL, cloneValues(query), encParams, form, out)
	if err != nil && IsSessionError(err) {
		if rerr := c.reauth(ctx, stale); rerr != nil {
			return fmt.Errorf("%w（重新登录失败: %v）", err, rerr)
		}
		return c.signedRequest(ctx, method, fullURL, cloneValues(query), encParams, form, out)
	}
	return err
}

// reauth 在会话失效时重新建立会话：优先 accessToken 刷新，失败再账号密码登录。
// stale 为失败请求所用的 sessionKey；若其他协程已完成重登（会话已变化）则直接复用。
func (c *Client) reauth(ctx context.Context, stale string) error {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	if cur := c.sessionKey(); cur != "" && cur != stale {
		return nil
	}
	if s := c.Session(); s != nil && s.AccessToken != "" {
		if err := c.RefreshSession(ctx); err == nil {
			return nil
		}
	}
	return c.Login(ctx)
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, vv := range v {
		out[k] = append([]string(nil), vv...)
	}
	return out
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func nowMillis() string { return fmt.Sprint(time.Now().UnixMilli()) }
