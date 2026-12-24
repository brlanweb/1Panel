package service

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/utils/encrypt"
)

// ctexcelBaseURL is a variable so tests can point it at a local server.
var ctexcelBaseURL = "https://www.ctexcel.com/newcteuk"

const (
	ctexcelTimeout         = 25 * time.Second
	ctexcelMaxBody         = 4 << 20
	ctexcelCodeNotLoggedIn = "1001"
)

var errCtexcelExpired = errors.New("ctexcel session expired")

// ctexcelRejected is a business refusal; Message is the site's own wording.
type ctexcelRejected struct {
	Code    string
	Message string
}

func (e *ctexcelRejected) Error() string {
	return fmt.Sprintf("ctexcel refused the request (%s): %s", e.Code, e.Message)
}

// ctexcelClient talks to the CTExcel self-care site with one number's cookies.
// It only logs in and reads; nothing here orders or tops up.
type ctexcelClient struct {
	base *url.URL
	http *http.Client
}

func newCtexcelClient(cookies map[string]string) (*ctexcelClient, error) {
	base, err := url.Parse(ctexcelBaseURL)
	if err != nil {
		return nil, err
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	items := make([]*http.Cookie, 0, len(cookies))
	for name, value := range cookies {
		items = append(items, &http.Cookie{Name: name, Value: value, Path: "/"})
	}
	jar.SetCookies(base, items)

	transport := directTransport()
	proxyURL, err := ctexcelProxyURL()
	if err != nil {
		return nil, err
	}
	if proxyURL != nil {
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &ctexcelClient{
		base: base,
		http: &http.Client{Jar: jar, Transport: transport, Timeout: ctexcelTimeout},
	}, nil
}

// ctexcelProxyURL is the panel proxy when one is configured, else nil.
func ctexcelProxyURL() (*url.URL, error) {
	addr := panelProxyAddr()
	if addr == "" {
		return nil, nil
	}
	proxyURL, err := url.Parse(addr)
	if err != nil {
		return nil, errors.New("the panel proxy address is invalid")
	}
	user, _ := settingRepo.GetValueByKey("ProxyUser")
	if user != "" {
		passwd, _ := settingRepo.GetValueByKey("ProxyPasswd")
		if passwd != "" {
			if passwd, err = encrypt.StringDecrypt(passwd); err != nil {
				return nil, errors.New("the panel proxy password cannot be decrypted")
			}
		}
		proxyURL.User = url.UserPassword(user, passwd)
	}
	return proxyURL, nil
}

func (c *ctexcelClient) cookies() map[string]string {
	result := make(map[string]string)
	for _, item := range c.http.Jar.Cookies(c.base) {
		result[item.Name] = item.Value
	}
	return result
}

func (c *ctexcelClient) do(method, path string, body []byte) (*http.Response, []byte, error) {
	var reader io.Reader
	if len(body) != 0 {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, strings.TrimRight(ctexcelBaseURL, "/")+path, reader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("lang", "zh")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, ctexcelMaxBody))
	return resp, data, err
}

// captcha fetches the picture as a data URL; it is tied to this client's cookies.
func (c *ctexcelClient) captcha() (string, error) {
	path := fmt.Sprintf("/verify/getVerifyCodeImage?modularId=1&time=%d", time.Now().UnixMilli())
	resp, data, err := c.do(http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	mime := http.DetectContentType(data)
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(mime, "image/") {
		return "", fmt.Errorf("ctexcel returned no captcha image (HTTP %d)", resp.StatusCode)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// post calls a JSON endpoint and returns its data object. Only requests with a
// payload are encrypted, as the site's own pages do.
func (c *ctexcelClient) post(path string, payload interface{}) (map[string]interface{}, error) {
	var body []byte
	if payload != nil {
		plain, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		if body, err = c.seal(path, plain); err != nil {
			return nil, err
		}
	}
	resp, raw, err := c.do(http.MethodPost, path, body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errCtexcelExpired
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &ctexcelRejected{Code: "429", Message: "too many requests"}
	}
	res, err := decodeJSONObject(raw)
	if err != nil {
		return nil, fmt.Errorf("ctexcel returned an unexpected response (HTTP %d)", resp.StatusCode)
	}
	code := jsonText(res["code"])
	switch code {
	case "0", "200":
		data, _ := res["data"].(map[string]interface{})
		return data, nil
	case ctexcelCodeNotLoggedIn, "401":
		return nil, errCtexcelExpired
	default:
		return nil, &ctexcelRejected{Code: code, Message: jsonText(res["message"])}
	}
}

func (c *ctexcelClient) login(mobile, password, verifyCode string) (map[string]interface{}, error) {
	return c.post("/login/doLogin", map[string]interface{}{
		"mobile":     mobile,
		"password":   password,
		"verifyCode": verifyCode,
		"type":       1,
	})
}

// snapshot reads the bundle page data. The user info only adds the number's
// state and balance, so its failure does not lose the bundles.
func (c *ctexcelClient) snapshot() (*dto.EsimSnapshot, error) {
	bundles, err := c.post("/logged/getMyBundleInfo/0", nil)
	if err != nil {
		return nil, err
	}
	user, err := c.post("/logged/getMycteUserInfo", nil)
	if errors.Is(err, errCtexcelExpired) {
		return nil, err
	}
	return parseCtexcelSnapshot(bundles, user), nil
}

// seal builds the encrypted envelope the site expects: the body in AES-CBC, the
// AES key in RSA and an HMAC over the request fields.
func (c *ctexcelClient) seal(path string, plain []byte) ([]byte, error) {
	resp, raw, err := c.do(http.MethodGet, "/api/encryption/publicKey", nil)
	if err != nil {
		return nil, err
	}
	res, err := decodeJSONObject(raw)
	if err != nil {
		return nil, fmt.Errorf("ctexcel returned no public key (HTTP %d)", resp.StatusCode)
	}
	publicKey, err := parseRSAPublicKey(jsonText(res["publicKey"]))
	if err != nil {
		return nil, err
	}
	aesKey, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	iv, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	requestData, err := ctexcelEncrypt(plain, aesKey, iv)
	if err != nil {
		return nil, err
	}
	encryptedKey, err := rsa.EncryptPKCS1v15(rand.Reader, publicKey, []byte(aesKey))
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	return json.Marshal(map[string]interface{}{
		"requestData": requestData,
		"encrypted":   base64.StdEncoding.EncodeToString(encryptedKey),
		"kid":         jsonText(res["kid"]),
		"iv":          iv,
		"ts":          ts,
		"nonce":       nonce,
		"sign":        ctexcelSign(aesKey, path, ts, nonce, iv, requestData),
	})
}

func ctexcelEncrypt(plain []byte, key, ivHex string) (string, error) {
	iv, err := hex.DecodeString(ivHex)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	pad := aes.BlockSize - len(plain)%aes.BlockSize
	padded := append(append([]byte{}, plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(padded, padded)
	return base64.StdEncoding.EncodeToString(padded), nil
}

func ctexcelSign(key, path, ts, nonce, iv, requestData string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(strings.Join([]string{path, ts, nonce, iv, requestData}, "|")))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func parseRSAPublicKey(text string) (*rsa.PublicKey, error) {
	var der []byte
	if block, _ := pem.Decode([]byte(text)); block != nil {
		der = block.Bytes
	} else {
		decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
		if err != nil {
			return nil, errors.New("ctexcel returned an invalid public key")
		}
		der = decoded
	}
	if key, err := x509.ParsePKIXPublicKey(der); err == nil {
		if rsaKey, ok := key.(*rsa.PublicKey); ok {
			return rsaKey, nil
		}
	}
	if key, err := x509.ParsePKCS1PublicKey(der); err == nil {
		return key, nil
	}
	return nil, errors.New("ctexcel returned an invalid public key")
}

func randomHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func decodeJSONObject(raw []byte) (map[string]interface{}, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var res map[string]interface{}
	if err := decoder.Decode(&res); err != nil {
		return nil, err
	}
	if res == nil {
		return nil, errors.New("empty response")
	}
	return res, nil
}

// jsonText renders a scalar; the site mixes numbers and numeric strings.
func jsonText(value interface{}) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func jsonObjects(value interface{}) []map[string]interface{} {
	items, _ := value.([]interface{})
	var result []map[string]interface{}
	for _, item := range items {
		if object, ok := item.(map[string]interface{}); ok {
			result = append(result, object)
		}
	}
	return result
}

// ctexcelAmount reads an allowance; ok is false when the field holds no amount.
func ctexcelAmount(value interface{}) (amount float64, unlimited, ok bool) {
	text := jsonText(value)
	if strings.EqualFold(text, "unlimited") {
		return 0, true, true
	}
	amount, err := strconv.ParseFloat(text, 64)
	return amount, false, err == nil
}

var (
	// Bundles whose main allowance is sold as "Europe including Switzerland".
	ctexcelEuropeSwissBundles = map[string]bool{
		"EUSW20GB_10DAYS": true, "EUSW30GB_10DAYS": true, "EUSW30GB_15DAYS": true,
		"EUSW50GB_15DAYS": true, "EUSW50GB_30DAYS": true, "EUSW100GB_30DAYS": true,
	}
	// The only bundles for which the site shows a separate Swiss allowance.
	ctexcelSwissBundles = map[string]bool{
		"EUSW20GB_10DAYS": true, "EU30GB_30DAYS": true, "EU60GB_30DAYS": true,
	}
	// China-only bundles: the site hides their UK allowance.
	ctexcelChinaBundles = map[string]bool{"CN15GB_365DAYS": true, "CN50GB_365DAYS": true}
)

func parseCtexcelSnapshot(data, user map[string]interface{}) *dto.EsimSnapshot {
	userInfo, _ := user["userInfo"].(map[string]interface{})
	snapshot := &dto.EsimSnapshot{
		UserType:  jsonText(data["userType"]),
		UserState: jsonText(userInfo["userState"]),
		Balance:   ctexcelBalance(userInfo, user, data),
		Bundles:   []dto.EsimBundle{},
		Addons:    []dto.EsimAddon{},
	}
	for _, item := range jsonObjects(data["bundleUsageList"]) {
		snapshot.Bundles = append(snapshot.Bundles, parseCtexcelBundle(item, snapshot.UserType))
	}

	overlays, _ := data["overlayList"].(map[string]interface{})
	categories := make([]string, 0, len(overlays))
	for category := range overlays {
		categories = append(categories, category)
	}
	sort.Strings(categories)
	for _, category := range categories {
		for _, item := range jsonObjects(overlays[category]) {
			snapshot.Addons = append(snapshot.Addons, parseCtexcelAddon(category, item))
		}
	}
	for _, item := range jsonObjects(data["reCnOverlay"]) {
		snapshot.Addons = append(snapshot.Addons, parseCtexcelAddon("reCn", item))
	}
	return snapshot
}

func parseCtexcelBundle(item map[string]interface{}, userType string) dto.EsimBundle {
	bundle := dto.EsimBundle{
		Code:     jsonText(item["bundleCode"]),
		Name:     jsonText(item["bundleName"]),
		Validity: jsonText(item["validity"]),
		ExpireAt: jsonText(item["bundleTime"]),
		Total:    jsonText(item["totalCount"]),
		Used:     jsonText(item["topupCount"]),
		Remain:   jsonText(item["remainCount"]),
		Data:     []dto.EsimUsage{},
		Others:   []dto.EsimUsage{},
	}
	usage := func(key, field string) dto.EsimUsage {
		remain, unlimited, _ := ctexcelAmount(item[field])
		total, _, _ := ctexcelAmount(item[field+"Total"])
		return dto.EsimUsage{Key: key, Remain: remain, Total: total, Unit: "MB", Unlimited: unlimited}
	}
	add := func(value dto.EsimUsage) {
		if value.Total > 0 || value.Unlimited {
			bundle.Data = append(bundle.Data, value)
		}
	}

	if ctexcelEuropeSwissBundles[bundle.Code] {
		main, swiss := usage("europeSwiss", "data"), usage("", "euCheData")
		main.Remain += swiss.Remain
		main.Total += swiss.Total
		add(main)
	} else {
		if !ctexcelChinaBundles[bundle.Code] {
			key := "uk"
			if userType == "1" {
				key = "ukEurope"
			}
			add(usage(key, "data"))
		}
		add(usage("europePart", "euCheData"))
	}
	add(usage("china", "zhData"))
	add(usage("europe", "eurData"))
	if ctexcelSwissBundles[bundle.Code] {
		add(usage("swiss", "chData"))
	}
	add(usage("shared", "ukCNData"))
	add(usage("ukChina", "zhukdata"))

	for _, field := range []struct{ name, unit string }{
		{"ukVoice", "minute"}, {"cnVoice", "minute"}, {"intVoice", "minute"}, {"ukCNVoice", "minute"},
		{"sms", "sms"}, {"smsIntl", "sms"}, {"intSms", "sms"}, {"ukCNSms", "sms"},
	} {
		remain, unlimited, ok := ctexcelAmount(item[field.name])
		// The site sends 0 for allowances a bundle never had, without a total to
		// tell them apart; only the two basic ones are worth showing at 0.
		basic := field.name == "ukVoice" || field.name == "sms"
		if !ok || (remain == 0 && !unlimited && !basic) {
			continue
		}
		key := field.name
		if key == "cnVoice" && userType == "1" {
			key = "chinaVoice"
		}
		bundle.Others = append(bundle.Others, dto.EsimUsage{
			Key: key, Remain: remain, Unit: field.unit, Unlimited: unlimited,
		})
	}
	return bundle
}

func parseCtexcelAddon(category string, item map[string]interface{}) dto.EsimAddon {
	details := jsonObjects(item["overlay"])
	if len(details) == 0 {
		details = []map[string]interface{}{item}
	}
	addon := dto.EsimAddon{
		Category: category,
		Name:     jsonText(item["name"]),
		ExpireAt: jsonText(item["expireTime"]),
		Items:    []dto.EsimUsage{},
	}
	if addon.ExpireAt == "" {
		addon.ExpireAt = jsonText(details[0]["expireTime"])
	}
	for _, detail := range details {
		remain, unlimited, ok := ctexcelAmount(detail["val"])
		if !ok {
			continue
		}
		total, _, _ := ctexcelAmount(detail["totalVal"])
		addon.Items = append(addon.Items, dto.EsimUsage{
			Name:      jsonText(detail["name"]),
			Remain:    remain,
			Total:     total,
			Unit:      jsonText(detail["unit"]),
			Unlimited: unlimited,
		})
	}
	return addon
}

// ctexcelBalance returns the first balance field the site sends, or "". Its own
// pages show none, and the referral reward must not be mistaken for one.
func ctexcelBalance(sources ...map[string]interface{}) string {
	for _, source := range sources {
		keys := make([]string, 0, len(source))
		for key := range source {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			lower := strings.ToLower(key)
			if !strings.Contains(lower, "balance") || strings.Contains(lower, "recommend") || strings.Contains(lower, "reward") {
				continue
			}
			if text := jsonText(source[key]); text != "" {
				return text
			}
		}
	}
	return ""
}
