package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/re"
	"github.com/glebarez/sqlite"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

const esimBundleJSON = `{"code":0,"data":{"userType":0,"bundleUsageList":[{
	"bundleName":"UK 30GB","bundleCode":"UK30","validity":30,"bundleTime":"2027-01-10 10:00:00",
	"totalCount":3,"topupCount":1,"remainCount":2,
	"data":"15360.00","dataTotal":"30720.00","euCheData":"1024","euCheDataTotal":"2048",
	"zhData":"0.00","zhDataTotal":"0.00","ukVoice":"UNLIMITED","sms":"98","intVoice":"0"}],
	"overlayList":{"1":[{"name":"Data add-on","val":"512","totalVal":"1024","unit":"MB","expireTime":"2027-01-01 00:00:00"}],"4":[]},
	"reCnOverlay":[{"overlay":[{"name":"China data","val":"100","totalVal":"200","unit":"MB","expireTime":"2027-02-01 00:00:00"}]}]}}`

// fakeCtexcel mimics the site: captcha 1234, password "secret", one session.
type fakeCtexcel struct {
	t       *testing.T
	key     *rsa.PrivateKey
	session string
	state   int
	down    bool
	limited bool
	reads   int
}

func (f *fakeCtexcel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cookie, _ := r.Cookie("SESSION")
	loggedIn := cookie != nil && f.session != "" && cookie.Value == f.session
	write := func(text string) { _, _ = io.WriteString(w, text) }
	switch r.URL.Path {
	case "/newcteuk/verify/getVerifyCodeImage":
		http.SetCookie(w, &http.Cookie{Name: "SESSION", Value: "captcha", Path: "/"})
		_, _ = w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0})
	case "/newcteuk/api/encryption/publicKey":
		der, _ := x509.MarshalPKIXPublicKey(&f.key.PublicKey)
		_ = json.NewEncoder(w).Encode(map[string]string{"kid": "k1", "publicKey": base64.StdEncoding.EncodeToString(der)})
	case "/newcteuk/login/doLogin":
		body := f.open(r)
		switch {
		case cookie == nil || cookie.Value != "captcha" || body["verifyCode"] != "1234":
			write(`{"code":500,"message":"wrong captcha"}`)
		case body["mobile"] != "07000000001" || body["password"] != "secret":
			write(`{"code":500,"message":"wrong password"}`)
		default:
			if f.state == 0 {
				f.session = "live"
				http.SetCookie(w, &http.Cookie{Name: "SESSION", Value: "live", Path: "/"})
			}
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 0, "data": map[string]int{"state": f.state}})
		}
	case "/newcteuk/logged/getMyBundleInfo/0":
		f.reads++
		switch {
		case f.limited:
			w.WriteHeader(http.StatusTooManyRequests)
		case f.down:
			w.WriteHeader(http.StatusBadGateway)
		case !loggedIn:
			write(`{"code":1001,"message":"expired","data":null}`)
		default:
			write(esimBundleJSON)
		}
	case "/newcteuk/logged/getMycteUserInfo":
		write(`{"code":0,"data":{"userInfo":{"userState":"Active"}}}`)
	default:
		f.t.Errorf("unexpected request %s", r.URL.Path)
	}
}

// open decrypts a request as the site would and checks its signature.
func (f *fakeCtexcel) open(r *http.Request) map[string]interface{} {
	var env map[string]string
	if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
		f.t.Fatalf("envelope: %v", err)
	}
	wrapped, _ := base64.StdEncoding.DecodeString(env["encrypted"])
	key, err := rsa.DecryptPKCS1v15(rand.Reader, f.key, wrapped)
	if err != nil {
		f.t.Fatalf("aes key: %v", err)
	}
	if env["sign"] != ctexcelSign(string(key), "/login/doLogin", env["ts"], env["nonce"], env["iv"], env["requestData"]) {
		f.t.Fatal("bad signature")
	}
	data, _ := base64.StdEncoding.DecodeString(env["requestData"])
	iv, _ := hex.DecodeString(env["iv"])
	block, err := aes.NewCipher(key)
	if err != nil {
		f.t.Fatal(err)
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(data, data)
	var body map[string]interface{}
	if err := json.Unmarshal(data[:len(data)-int(data[len(data)-1])], &body); err != nil {
		f.t.Fatalf("body: %v", err)
	}
	return body
}

func setupEsim(t *testing.T) *fakeCtexcel {
	t.Helper()
	re.Init()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	site := &fakeCtexcel{t: t, key: key}
	server := httptest.NewServer(site)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.EsimAccount{}, &model.Setting{}); err != nil {
		t.Fatal(err)
	}
	oldDB, oldKey, oldURL, oldLog := global.DB, global.CONF.Base.EncryptKey, ctexcelBaseURL, global.LOG
	global.DB, global.CONF.Base.EncryptKey = db, "esim-test-key-16"
	ctexcelBaseURL = server.URL + "/newcteuk"
	global.LOG = logrus.New()
	t.Cleanup(func() {
		server.Close()
		global.DB, global.CONF.Base.EncryptKey, ctexcelBaseURL, global.LOG = oldDB, oldKey, oldURL, oldLog
	})
	return site
}

func createTestEsim(t *testing.T, s *EsimService) dto.EsimInfo {
	t.Helper()
	info, err := s.Create(dto.EsimCreate{Name: "one", Mobile: "07000000001", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func loginTestEsim(t *testing.T, s *EsimService, id uint, code string) dto.EsimResult {
	t.Helper()
	captcha, err := s.Captcha(id)
	if err != nil || !strings.HasPrefix(captcha.Image, "data:image/jpeg;base64,") {
		t.Fatalf("captcha: %v %q", err, captcha.Image)
	}
	result, err := s.Login(dto.EsimLogin{ID: id, VerifyCode: code})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestEsimLoginReusesSessionUntilItExpires(t *testing.T) {
	site := setupEsim(t)
	s := &EsimService{}
	info := createTestEsim(t, s)

	if result := loginTestEsim(t, s, info.ID, "0000"); result.Success || result.Reason != esimReasonRejected || result.Message != "wrong captcha (500)" {
		t.Fatalf("wrong captcha: %+v", result)
	}
	// A captcha can only be answered once.
	if result, _ := s.Login(dto.EsimLogin{ID: info.ID, VerifyCode: "1234"}); result.Reason != esimReasonCaptchaExpired {
		t.Fatalf("reused captcha: %+v", result)
	}
	if result := loginTestEsim(t, s, info.ID, "1234"); !result.Success || result.Account.Status != esimStatusOnline {
		t.Fatalf("login: %+v", result)
	}

	stored, _ := esimRepo.Get(repo.WithByID(info.ID))
	if strings.Contains(stored.Password, "secret") || strings.Contains(stored.Session, "live") || stored.Session == "" {
		t.Fatalf("credentials are not encrypted: %+v", stored)
	}
	if result, err := s.Refresh(info.ID); err != nil || !result.Success {
		t.Fatalf("refresh with saved cookies: %+v %v", result, err)
	}

	// A network failure keeps the login.
	site.down = true
	if result, _ := s.Refresh(info.ID); result.Reason != esimReasonNetwork || result.Account.Status != esimStatusOnline {
		t.Fatalf("network failure: %+v", result)
	}
	site.down = false
	if result, _ := s.Refresh(info.ID); !result.Success {
		t.Fatalf("refresh after network failure: %+v", result)
	}

	site.session = "gone"
	result, _ := s.Refresh(info.ID)
	if result.Reason != esimReasonExpired || result.Account.Status != esimStatusExpired || result.Account.Snapshot == nil {
		t.Fatalf("expired session must keep the last data: %+v", result)
	}
}

func TestEsimKeepAlive(t *testing.T) {
	site := setupEsim(t)
	s := &EsimService{}
	info := createTestEsim(t, s)
	t.Cleanup(func() { esimPaused.Delete(info.ID) })

	s.KeepAlive()
	if site.reads != 0 {
		t.Fatal("a number without a login must not be queried")
	}
	loginTestEsim(t, s, info.ID, "1234")
	s.KeepAlive()
	if site.reads != 2 {
		t.Fatalf("reads = %d, want 2", site.reads)
	}

	// A refusal stops the background queries but keeps the login.
	site.limited = true
	s.KeepAlive()
	s.KeepAlive()
	if stored, _ := esimRepo.Get(repo.WithByID(info.ID)); site.reads != 3 || stored.Status != esimStatusOnline {
		t.Fatalf("refused: reads = %d, status = %s", site.reads, stored.Status)
	}
	site.limited = false
	if result, _ := s.Refresh(info.ID); !result.Success {
		t.Fatalf("manual refresh: %+v", result)
	}
	s.KeepAlive()
	if site.reads != 5 {
		t.Fatalf("a successful refresh must resume the background queries, reads = %d", site.reads)
	}

	// An expired session is left to the user.
	site.session = "gone"
	s.KeepAlive()
	s.KeepAlive()
	if stored, _ := esimRepo.Get(repo.WithByID(info.ID)); site.reads != 6 || stored.Status != esimStatusExpired {
		t.Fatalf("expired: reads = %d, status = %s", site.reads, stored.Status)
	}
}

func TestEsimWeakPasswordIsNotALogin(t *testing.T) {
	site := setupEsim(t)
	site.state = 2
	s := &EsimService{}
	info := createTestEsim(t, s)
	if result := loginTestEsim(t, s, info.ID, "1234"); result.Success || result.Reason != esimReasonChangePassword {
		t.Fatalf("weak password: %+v", result)
	}
}

func TestEsimWrongPasswordIsNamed(t *testing.T) {
	site := setupEsim(t)
	site.state = 3
	s := &EsimService{}
	info := createTestEsim(t, s)
	if result := loginTestEsim(t, s, info.ID, "1234"); result.Success || result.Reason != esimReasonWrongPassword {
		t.Fatalf("wrong password: %+v", result)
	}
}

func TestEsimUpdateMobileDropsSession(t *testing.T) {
	setupEsim(t)
	s := &EsimService{}
	info := createTestEsim(t, s)
	loginTestEsim(t, s, info.ID, "1234")

	if err := s.Update(dto.EsimUpdate{ID: info.ID, Name: "renamed", Mobile: "07000000001"}); err != nil {
		t.Fatal(err)
	}
	if stored, _ := esimRepo.Get(repo.WithByID(info.ID)); stored.Session == "" || stored.Name != "renamed" {
		t.Fatalf("a rename must keep the session: %+v", stored)
	}
	if err := s.Update(dto.EsimUpdate{ID: info.ID, Name: "renamed", Mobile: "07000000002"}); err != nil {
		t.Fatal(err)
	}
	stored, _ := esimRepo.Get(repo.WithByID(info.ID))
	if stored.Session != "" || stored.Snapshot != "" || stored.LastSyncAt != nil || stored.Password == "" {
		t.Fatalf("a new number must start clean: %+v", stored)
	}
}

func TestParseCtexcelSnapshot(t *testing.T) {
	res, err := decodeJSONObject([]byte(esimBundleJSON))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := parseCtexcelSnapshot(res["data"].(map[string]interface{}), nil)
	if len(snapshot.Bundles) != 1 || len(snapshot.Addons) != 2 || snapshot.Balance != "" {
		t.Fatalf("snapshot: %+v", snapshot)
	}
	bundle := snapshot.Bundles[0]
	if len(bundle.Data) != 2 || bundle.Data[0].Key != "uk" || bundle.Data[0].Remain != 15360 || bundle.Data[0].Total != 30720 || bundle.Data[1].Key != "europePart" {
		t.Fatalf("data: %+v", bundle.Data)
	}
	if len(bundle.Others) != 2 || !bundle.Others[0].Unlimited || bundle.Others[1].Remain != 98 {
		t.Fatalf("others: %+v", bundle.Others)
	}
	if addon := snapshot.Addons[1]; addon.Category != "reCn" || addon.ExpireAt != "2027-02-01 00:00:00" || addon.Items[0].Remain != 100 {
		t.Fatalf("addon: %+v", addon)
	}

	swiss := parseCtexcelBundle(map[string]interface{}{
		"bundleCode": "EUSW30GB_10DAYS", "data": "100", "dataTotal": "200", "euCheData": "10", "euCheDataTotal": "20",
	}, "0")
	if len(swiss.Data) != 1 || swiss.Data[0].Key != "europeSwiss" || swiss.Data[0].Remain != 110 || swiss.Data[0].Total != 220 {
		t.Fatalf("swiss: %+v", swiss.Data)
	}
}

func TestCtexcelBalanceIgnoresReferralReward(t *testing.T) {
	if got := ctexcelBalance(nil, map[string]interface{}{"recommendBalance": "9", "accountBalance": "5.20"}); got != "5.20" {
		t.Fatalf("balance = %q", got)
	}
}
