package cloud189

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	reCaptchaToken = regexp.MustCompile(`'captchaToken' value='(.+?)'`)
	reLt           = regexp.MustCompile(`lt = "(.+?)"`)
	reParamID      = regexp.MustCompile(`paramId = "(.+?)"`)
	reReqID        = regexp.MustCompile(`reqId = "(.+?)"`)
)

// ErrCaptchaRequired 需要图形验证码但未配置 Config.Captcha。
// CaptchaRequiredError 也满足 errors.Is(err, ErrCaptchaRequired)。
var ErrCaptchaRequired = errors.New("cloud189: 登录需要图形验证码，请配置 Config.Captcha")

// ErrCaptchaExpired 提交验证码时没有待完成的登录（已过期或已被使用）。
var ErrCaptchaExpired = errors.New("cloud189: 验证码已过期，请重新获取")

// pendingLoginTTL 是一次待输入验证码的登录保留时长；验证码本身也会很快失效。
const pendingLoginTTL = 5 * time.Minute

// CaptchaRequiredError 在未配置 Config.Captcha 时返回：登录状态已暂存在 Client
// 上，调用方把 Image 交给人工识别后调用 LoginWithCaptcha 完成登录。
type CaptchaRequiredError struct {
	Image []byte
}

func (e *CaptchaRequiredError) Error() string {
	return "cloud189: 登录需要图形验证码"
}

func (e *CaptchaRequiredError) Is(target error) bool { return target == ErrCaptchaRequired }

// IsCaptchaRequired 判断 err 是否为需要验证码，并返回验证码图片。
func IsCaptchaRequired(err error) ([]byte, bool) {
	var ce *CaptchaRequiredError
	if errors.As(err, &ce) {
		return ce.Image, true
	}
	return nil, false
}

type loginParams struct {
	CaptchaToken string
	Lt           string
	ParamID      string
	ReqID        string
}

// pendingLogin 是等待人工输入验证码的登录上下文。验证码与 lt/REQID 以及
// cookie 绑定，所以必须用同一个 Client 提交。
type pendingLogin struct {
	lp      *loginParams
	encUser string
	encPass string
	at      time.Time
}

// Login 使用账号密码模拟网页（PC 统一登录）登录。
func (c *Client) Login(ctx context.Context) error {
	if c.cfg.Username == "" || c.cfg.Password == "" {
		return errors.New("cloud189: 未配置账号或密码")
	}
	lp, err := c.fetchLoginParams(ctx)
	if err != nil {
		return err
	}
	pre, pubKey, err := c.fetchEncryptConf(ctx)
	if err != nil {
		return err
	}
	encUser, err := rsaEncryptHex(pubKey, c.cfg.Username)
	if err != nil {
		return err
	}
	encPass, err := rsaEncryptHex(pubKey, c.cfg.Password)
	if err != nil {
		return err
	}
	encUser, encPass = pre+encUser, pre+encPass

	vcode := ""
	need, err := c.needCaptcha(ctx, lp, encUser)
	if err != nil {
		return err
	}
	if need {
		img, err := c.fetchCaptchaImage(ctx, lp)
		if err != nil {
			return err
		}
		if c.cfg.Captcha == nil {
			c.pendMu.Lock()
			c.pending = &pendingLogin{lp: lp, encUser: encUser, encPass: encPass, at: time.Now()}
			c.pendMu.Unlock()
			return &CaptchaRequiredError{Image: img}
		}
		if vcode, err = c.cfg.Captcha(ctx, img); err != nil {
			return fmt.Errorf("cloud189: 验证码识别失败: %w", err)
		}
	}
	return c.submitLogin(ctx, lp, encUser, encPass, vcode)
}

// LoginWithCaptcha 用人工识别的验证码完成上一次 Login 暂存的登录。
// 暂存状态只能使用一次；验证码错误时需重新调用 Login 获取新验证码。
func (c *Client) LoginWithCaptcha(ctx context.Context, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return errors.New("cloud189: 验证码不能为空")
	}
	c.pendMu.Lock()
	p := c.pending
	c.pending = nil
	c.pendMu.Unlock()
	if p == nil || time.Since(p.at) > pendingLoginTTL {
		return ErrCaptchaExpired
	}
	return c.submitLogin(ctx, p.lp, p.encUser, p.encPass, code)
}

func (c *Client) submitLogin(ctx context.Context, lp *loginParams, encUser, encPass, vcode string) error {
	form := url.Values{
		"appKey":       {appID},
		"accountType":  {accountType},
		"userName":     {encUser},
		"password":     {encPass},
		"validateCode": {vcode},
		"captchaToken": {lp.CaptchaToken},
		"returnUrl":    {returnURL},
		"dynamicCheck": {"FALSE"},
		"clientType":   {clientType},
		"cb_SaveName":  {"1"},
		"isOauth2":     {"false"},
		"state":        {""},
		"paramId":      {lp.ParamID},
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, authURL+"/api/logbox/oauth2/loginSubmit.do",
		strings.NewReader(form.Encode()))
	c.authHeaders(req, lp)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	body, err := c.doRaw(req)
	if err != nil {
		return err
	}
	var lr struct {
		Result int    `json:"result"`
		Msg    string `json:"msg"`
		ToURL  string `json:"toUrl"`
	}
	if err := json.Unmarshal(body, &lr); err != nil {
		return fmt.Errorf("cloud189: 登录响应解析失败: %s", truncate(string(body), 300))
	}
	if lr.Result != 0 || lr.ToURL == "" {
		return fmt.Errorf("cloud189: 登录失败(result=%d): %s", lr.Result, lr.Msg)
	}

	q := clientSuffix()
	q.Set("redirectURL", lr.ToURL)
	return c.getSession(ctx, q)
}

// RefreshSession 使用 accessToken 换取新的 sessionKey（无需密码和验证码）。
func (c *Client) RefreshSession(ctx context.Context) error {
	s := c.Session()
	if s == nil || s.AccessToken == "" {
		return errors.New("cloud189: 无 accessToken")
	}
	q := clientSuffix()
	q.Set("appId", appID)
	q.Set("accessToken", s.AccessToken)
	return c.getSession(ctx, q)
}

func (c *Client) getSession(ctx context.Context, q url.Values) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, apiURL+"/getSessionForPC.action?"+q.Encode(), nil)
	req.Header.Set("Accept", "application/json;charset=UTF-8")
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("X-Request-ID", uuid4())
	body, err := c.doRaw(req)
	if err != nil {
		return err
	}
	if err := checkErr(body); err != nil {
		return err
	}
	var s Session
	if err := json.Unmarshal(body, &s); err != nil || s.SessionKey == "" {
		return fmt.Errorf("cloud189: 获取 session 失败: %s", truncate(string(body), 300))
	}
	if s.AccessToken == "" {
		if old := c.Session(); old != nil {
			s.AccessToken, s.RefreshToken = old.AccessToken, old.RefreshToken
		}
	}
	c.SetSession(&s)
	c.saveSession()
	return nil
}

func (c *Client) fetchLoginParams(ctx context.Context) (*loginParams, error) {
	q := clientSuffix()
	q.Set("appId", appID)
	q.Set("clientType", clientType)
	q.Set("returnURL", returnURL)
	q.Set("timeStamp", nowMillis())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, webURL+"/api/portal/unifyLoginForPC.action?"+q.Encode(), nil)
	req.Header.Set("User-Agent", defaultUA)
	body, err := c.doRaw(req)
	if err != nil {
		return nil, err
	}
	s := string(body)
	get := func(re *regexp.Regexp) string {
		if m := re.FindStringSubmatch(s); len(m) > 1 {
			return m[1]
		}
		return ""
	}
	lp := &loginParams{
		CaptchaToken: get(reCaptchaToken),
		Lt:           get(reLt),
		ParamID:      get(reParamID),
		ReqID:        get(reReqID),
	}
	if lp.Lt == "" || lp.ReqID == "" {
		return nil, fmt.Errorf("cloud189: 无法解析登录页参数，页面可能已改版: %s", truncate(s, 200))
	}
	return lp, nil
}

func (c *Client) fetchEncryptConf(ctx context.Context) (pre, pubKey string, err error) {
	form := url.Values{"appId": {appID}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, authURL+"/api/logbox/config/encryptConf.do",
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", defaultUA)
	body, err := c.doRaw(req)
	if err != nil {
		return "", "", err
	}
	var r struct {
		Result int `json:"result"`
		Data   struct {
			Pre    string `json:"pre"`
			PubKey string `json:"pubKey"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &r); err != nil || r.Data.PubKey == "" {
		return "", "", fmt.Errorf("cloud189: 获取加密配置失败: %s", truncate(string(body), 200))
	}
	return r.Data.Pre, r.Data.PubKey, nil
}

func (c *Client) needCaptcha(ctx context.Context, lp *loginParams, encUser string) (bool, error) {
	form := url.Values{"appKey": {appID}, "accountType": {accountType}, "userName": {encUser}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, authURL+"/api/logbox/oauth2/needcaptcha.do",
		strings.NewReader(form.Encode()))
	c.authHeaders(req, lp)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	body, err := c.doRaw(req)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(body)) != "0", nil
}

func (c *Client) fetchCaptchaImage(ctx context.Context, lp *loginParams) ([]byte, error) {
	q := url.Values{"token": {lp.CaptchaToken}, "REQID": {lp.ReqID}, "rnd": {nowMillis()}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, authURL+"/api/logbox/oauth2/picCaptcha.do?"+q.Encode(), nil)
	c.authHeaders(req, lp)
	return c.doRaw(req)
}

func (c *Client) authHeaders(req *http.Request, lp *loginParams) {
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Referer", authURL)
	req.Header.Set("REQID", lp.ReqID)
	req.Header.Set("lt", lp.Lt)
}

func (c *Client) doRaw(req *http.Request) ([]byte, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}
