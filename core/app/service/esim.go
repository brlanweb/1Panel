package service

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/buserr"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/encrypt"
)

const (
	esimStatusNew     = "new"
	esimStatusOnline  = "online"
	esimStatusExpired = "expired"

	esimReasonExpired        = "expired"
	esimReasonRejected       = "rejected"
	esimReasonNetwork        = "network"
	esimReasonCaptchaExpired = "captchaExpired"
	esimReasonChangePassword = "changePassword"
	esimReasonWrongPassword  = "wrongPassword"

	esimCaptchaTTL = 5 * time.Minute
)

type IEsimService interface {
	List() ([]dto.EsimInfo, error)
	Create(req dto.EsimCreate) (dto.EsimInfo, error)
	Update(req dto.EsimUpdate) error
	Delete(id uint) error
	Captcha(id uint) (dto.EsimCaptcha, error)
	Login(req dto.EsimLogin) (dto.EsimResult, error)
	Refresh(id uint) (dto.EsimResult, error)
	KeepAlive()
}

func NewIEsimService() IEsimService {
	return &EsimService{}
}

type EsimService struct{}

type esimPendingLogin struct {
	client    *ctexcelClient
	createdAt time.Time
}

var (
	// esimPending holds the cookies of a captcha waiting for its answer. They
	// stay apart from the stored session until the login succeeds.
	esimPending sync.Map // account id → esimPendingLogin
	// esimLocks keeps a refresh and a login of one number from overwriting
	// each other's session.
	esimLocks sync.Map // account id → *sync.Mutex
	// esimPaused lists the numbers the site refused in the background. They are
	// left alone until a query started by the user succeeds.
	esimPaused sync.Map // account id → struct{}
)

func lockEsim(id uint) func() {
	value, _ := esimLocks.LoadOrStore(id, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	mutex.Lock()
	return mutex.Unlock
}

func (s *EsimService) List() ([]dto.EsimInfo, error) {
	accounts, err := esimRepo.GetList(repo.WithOrderAsc("id"))
	if err != nil {
		return nil, err
	}
	list := make([]dto.EsimInfo, 0, len(accounts))
	for _, account := range accounts {
		list = append(list, toEsimInfo(account))
	}
	return list, nil
}

func (s *EsimService) Create(req dto.EsimCreate) (dto.EsimInfo, error) {
	req.Mobile = strings.TrimSpace(req.Mobile)
	if existing, _ := esimRepo.Get(esimRepo.WithByMobile(req.Mobile)); existing.ID != 0 {
		return dto.EsimInfo{}, buserr.New("ErrRecordExist")
	}
	password, err := encrypt.StringEncrypt(req.Password)
	if err != nil {
		return dto.EsimInfo{}, err
	}
	account := model.EsimAccount{
		Name:     strings.TrimSpace(req.Name),
		Mobile:   req.Mobile,
		Password: password,
		Status:   esimStatusNew,
	}
	if err := esimRepo.Create(&account); err != nil {
		return dto.EsimInfo{}, err
	}
	return toEsimInfo(account), nil
}

func (s *EsimService) Update(req dto.EsimUpdate) error {
	defer lockEsim(req.ID)()
	account, err := esimRepo.Get(repo.WithByID(req.ID))
	if err != nil {
		return buserr.New("ErrRecordNotFound")
	}
	req.Mobile = strings.TrimSpace(req.Mobile)
	vars := map[string]interface{}{"name": strings.TrimSpace(req.Name)}
	if req.Mobile != account.Mobile {
		if existing, _ := esimRepo.Get(esimRepo.WithByMobile(req.Mobile)); existing.ID != 0 {
			return buserr.New("ErrRecordExist")
		}
		// Another number: its session and data must not carry over.
		vars["mobile"] = req.Mobile
		vars["session"] = ""
		vars["snapshot"] = ""
		vars["status"] = esimStatusNew
		vars["last_sync_at"] = nil
		esimPending.Delete(req.ID)
	}
	if req.Password != "" {
		password, err := encrypt.StringEncrypt(req.Password)
		if err != nil {
			return err
		}
		vars["password"] = password
	}
	return esimRepo.Update(req.ID, vars)
}

func (s *EsimService) Delete(id uint) error {
	defer lockEsim(id)()
	esimPending.Delete(id)
	return esimRepo.Delete(repo.WithByID(id))
}

func (s *EsimService) Captcha(id uint) (dto.EsimCaptcha, error) {
	if _, err := esimRepo.Get(repo.WithByID(id)); err != nil {
		return dto.EsimCaptcha{}, buserr.New("ErrRecordNotFound")
	}
	client, err := newCtexcelClient(nil)
	if err != nil {
		return dto.EsimCaptcha{}, err
	}
	image, err := client.captcha()
	if err != nil {
		return dto.EsimCaptcha{}, err
	}
	esimPending.Store(id, esimPendingLogin{client: client, createdAt: time.Now()})
	return dto.EsimCaptcha{Image: image}, nil
}

// Login answers the captcha once. A failure is never retried here: the site
// may lock a number after repeated wrong passwords.
func (s *EsimService) Login(req dto.EsimLogin) (dto.EsimResult, error) {
	defer lockEsim(req.ID)()
	account, err := esimRepo.Get(repo.WithByID(req.ID))
	if err != nil {
		return dto.EsimResult{}, buserr.New("ErrRecordNotFound")
	}
	value, ok := esimPending.LoadAndDelete(req.ID)
	if !ok || time.Since(value.(esimPendingLogin).createdAt) > esimCaptchaTTL {
		return esimFailure(account, esimReasonCaptchaExpired, ""), nil
	}
	password, err := encrypt.StringDecrypt(account.Password)
	if err != nil {
		return dto.EsimResult{}, err
	}

	client := value.(esimPendingLogin).client
	data, err := client.login(account.Mobile, password, strings.TrimSpace(req.VerifyCode))
	if err != nil {
		return esimFailureFromError(account, err), nil
	}
	state := jsonText(data["state"])
	global.LOG.Infof("esim login for account %d answered, state: %s", account.ID, state)
	switch state {
	case "2":
		return esimFailure(account, esimReasonChangePassword, ""), nil
	case "3":
		return esimFailure(account, esimReasonWrongPassword, ""), nil
	}
	return s.sync(account, client)
}

// Refresh reuses the stored cookies; it never asks for a captcha.
func (s *EsimService) Refresh(id uint) (dto.EsimResult, error) {
	defer lockEsim(id)()
	account, err := esimRepo.Get(repo.WithByID(id))
	if err != nil {
		return dto.EsimResult{}, buserr.New("ErrRecordNotFound")
	}
	if account.Session == "" {
		return esimFailure(account, esimReasonExpired, ""), nil
	}
	text, err := encrypt.StringDecrypt(account.Session)
	if err != nil {
		return dto.EsimResult{}, err
	}
	var cookies map[string]string
	if err := json.Unmarshal([]byte(text), &cookies); err != nil {
		return dto.EsimResult{}, err
	}
	client, err := newCtexcelClient(cookies)
	if err != nil {
		return dto.EsimResult{}, err
	}
	return s.sync(account, client)
}

// KeepAlive reads every logged-in number with its stored cookies, so that the
// site sees the session in use. The site has no token to renew; once a session
// is gone, only the user can log in again.
func (s *EsimService) KeepAlive() {
	accounts, err := esimRepo.GetList(repo.WithOrderAsc("id"))
	if err != nil {
		global.LOG.Errorf("load esim accounts failed, err: %v", err)
		return
	}
	for _, account := range accounts {
		if account.Status != esimStatusOnline {
			continue
		}
		if _, paused := esimPaused.Load(account.ID); paused {
			continue
		}
		result, err := s.Refresh(account.ID)
		if err != nil {
			global.LOG.Errorf("keep esim account %d alive failed, err: %v", account.ID, err)
			continue
		}
		if result.Reason == esimReasonRejected || result.Reason == esimReasonChangePassword {
			// The refusal may concern this server and not just the number, so
			// the rest of the round is skipped as well.
			esimPaused.Store(account.ID, struct{}{})
			global.LOG.Warnf("esim account %d is no longer refreshed in the background", account.ID)
			return
		}
	}
}

func (s *EsimService) sync(account model.EsimAccount, client *ctexcelClient) (dto.EsimResult, error) {
	snapshot, queryErr := client.snapshot()
	if errors.Is(queryErr, errCtexcelExpired) {
		// The last data stays on the card; only the session is gone.
		global.LOG.Infof("esim session of account %d expired", account.ID)
		account.Status = esimStatusExpired
		if err := esimRepo.Update(account.ID, map[string]interface{}{"status": account.Status, "session": ""}); err != nil {
			return dto.EsimResult{}, err
		}
		return esimFailure(account, esimReasonExpired, ""), nil
	}

	// Any other failure keeps the session, so the login is not lost to a
	// network error.
	cookies, err := json.Marshal(client.cookies())
	if err != nil {
		return dto.EsimResult{}, err
	}
	session, err := encrypt.StringEncrypt(string(cookies))
	if err != nil {
		return dto.EsimResult{}, err
	}
	account.Status = esimStatusOnline
	vars := map[string]interface{}{"status": account.Status, "session": session}
	if queryErr == nil {
		content, err := json.Marshal(snapshot)
		if err != nil {
			return dto.EsimResult{}, err
		}
		now := time.Now()
		account.Snapshot, account.LastSyncAt = string(content), &now
		vars["snapshot"], vars["last_sync_at"] = account.Snapshot, now
		esimPaused.Delete(account.ID)
	}
	if err := esimRepo.Update(account.ID, vars); err != nil {
		return dto.EsimResult{}, err
	}
	if queryErr != nil {
		return esimFailureFromError(account, queryErr), nil
	}
	return dto.EsimResult{Success: true, Account: toEsimInfo(account)}, nil
}

func esimFailure(account model.EsimAccount, reason, message string) dto.EsimResult {
	return dto.EsimResult{Reason: reason, Message: message, Account: toEsimInfo(account)}
}

func esimFailureFromError(account model.EsimAccount, err error) dto.EsimResult {
	global.LOG.Warnf("esim request for account %d failed, err: %v", account.ID, err)
	var rejected *ctexcelRejected
	switch {
	case errors.As(err, &rejected):
		reason := esimReasonRejected
		if rejected.Code == "10256" || rejected.Code == "10292" {
			reason = esimReasonChangePassword
		}
		return esimFailure(account, reason, strings.TrimSpace(rejected.Message+" ("+rejected.Code+")"))
	case errors.Is(err, errCtexcelExpired):
		return esimFailure(account, esimReasonExpired, "")
	default:
		return esimFailure(account, esimReasonNetwork, err.Error())
	}
}

func toEsimInfo(account model.EsimAccount) dto.EsimInfo {
	info := dto.EsimInfo{
		ID:         account.ID,
		Name:       account.Name,
		Mobile:     account.Mobile,
		Status:     account.Status,
		LastSyncAt: account.LastSyncAt,
	}
	if account.Snapshot != "" {
		var snapshot dto.EsimSnapshot
		if err := json.Unmarshal([]byte(account.Snapshot), &snapshot); err == nil {
			info.Snapshot = &snapshot
		}
	}
	return info
}
