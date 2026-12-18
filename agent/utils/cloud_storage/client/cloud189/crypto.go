package cloud189

import (
	"bytes"
	"crypto/aes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// rsaEncryptHex 用登录页下发的 RSA 公钥（PKCS1v15）加密，输出 hex。
func rsaEncryptHex(pubKeyB64, plain string) (string, error) {
	pemStr := "-----BEGIN PUBLIC KEY-----\n" + pubKeyB64 + "\n-----END PUBLIC KEY-----"
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return "", errors.New("cloud189: 无法解析 RSA 公钥")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return "", fmt.Errorf("cloud189: 解析 RSA 公钥失败: %w", err)
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return "", errors.New("cloud189: 公钥不是 RSA 类型")
	}
	out, err := rsa.EncryptPKCS1v15(rand.Reader, rsaPub, []byte(plain))
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(out), nil
}

// aesECBEncryptHex AES-128-ECB + PKCS7，key 取 sessionSecret 前 16 字节，输出小写 hex。
// 上传接口的 params 参数使用此方式加密。
func aesECBEncryptHex(plain, sessionSecret string) (string, error) {
	if len(sessionSecret) < 16 {
		return "", errors.New("cloud189: sessionSecret 长度不足")
	}
	block, err := aes.NewCipher([]byte(sessionSecret[:16]))
	if err != nil {
		return "", err
	}
	bs := block.BlockSize()
	pad := bs - len(plain)%bs
	data := append([]byte(plain), bytes.Repeat([]byte{byte(pad)}, pad)...)
	out := make([]byte, len(data))
	for i := 0; i < len(data); i += bs {
		block.Encrypt(out[i:i+bs], data[i:i+bs])
	}
	return hex.EncodeToString(out), nil
}

var reURLPath = regexp.MustCompile(`://[^/]+((/[^/\s?#]+)*)`)

// signature 计算 api.cloud.189.cn / upload.cloud.189.cn 所需的请求签名。
func signature(sessionSecret, sessionKey, method, fullURL, date, params string) string {
	var path string
	if m := reURLPath.FindStringSubmatch(fullURL); len(m) > 1 {
		path = m[1]
	}
	data := fmt.Sprintf("SessionKey=%s&Operate=%s&RequestURI=%s&Date=%s", sessionKey, method, path, date)
	if params != "" {
		data += "&params=" + params
	}
	mac := hmac.New(sha1.New, []byte(sessionSecret))
	mac.Write([]byte(data))
	return strings.ToUpper(hex.EncodeToString(mac.Sum(nil)))
}

func httpDate() string { return time.Now().UTC().Format(http.TimeFormat) }

func md5HexUpper(b []byte) string {
	s := md5.Sum(b)
	return strings.ToUpper(hex.EncodeToString(s[:]))
}

func uuid4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
