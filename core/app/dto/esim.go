package dto

import "time"

type EsimCreate struct {
	Name     string `json:"name" validate:"required,max=64"`
	Mobile   string `json:"mobile" validate:"required,max=12"`
	Password string `json:"password" validate:"required"`
}

// EsimUpdate keeps the stored password when Password is empty.
type EsimUpdate struct {
	ID       uint   `json:"id" validate:"required"`
	Name     string `json:"name" validate:"required,max=64"`
	Mobile   string `json:"mobile" validate:"required,max=12"`
	Password string `json:"password"`
}

type EsimLogin struct {
	ID         uint   `json:"id" validate:"required"`
	VerifyCode string `json:"verifyCode" validate:"required,max=8"`
}

type EsimCaptcha struct {
	Image string `json:"image"`
}

type EsimInfo struct {
	ID         uint          `json:"id"`
	Name       string        `json:"name"`
	Mobile     string        `json:"mobile"`
	Status     string        `json:"status"`
	LastSyncAt *time.Time    `json:"lastSyncAt"`
	Snapshot   *EsimSnapshot `json:"snapshot"`
}

// EsimResult reports a login or refresh. A refused login or an expired site
// session is a normal outcome, not an API error: Reason tells the page what
// happened and Message carries the site's own wording.
type EsimResult struct {
	Success bool     `json:"success"`
	Reason  string   `json:"reason"`
	Message string   `json:"message"`
	Account EsimInfo `json:"account"`
}

type EsimSnapshot struct {
	UserType  string       `json:"userType"`
	UserState string       `json:"userState"`
	Balance   string       `json:"balance"`
	Bundles   []EsimBundle `json:"bundles"`
	Addons    []EsimAddon  `json:"addons"`
}

type EsimBundle struct {
	Code     string      `json:"code"`
	Name     string      `json:"name"`
	Validity string      `json:"validity"`
	ExpireAt string      `json:"expireAt"`
	Total    string      `json:"total"`
	Used     string      `json:"used"`
	Remain   string      `json:"remain"`
	Data     []EsimUsage `json:"data"`
	Others   []EsimUsage `json:"others"`
}

type EsimAddon struct {
	Category string      `json:"category"`
	Name     string      `json:"name"`
	ExpireAt string      `json:"expireAt"`
	Items    []EsimUsage `json:"items"`
}

// EsimUsage is a remaining allowance. Total is 0 when the site gives none.
type EsimUsage struct {
	Key       string  `json:"key"`
	Name      string  `json:"name"`
	Remain    float64 `json:"remain"`
	Total     float64 `json:"total"`
	Unit      string  `json:"unit"`
	Unlimited bool    `json:"unlimited"`
}
