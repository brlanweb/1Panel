package dto

import (
	"testing"

	"github.com/go-playground/validator/v10"
)

// The UI sends the shipped defaults (MaxRequests 0 = rule off, empty lists).
func TestGuardConfigDefaultsPassValidation(t *testing.T) {
	v := validator.New()
	cfg := WebsiteGuardConfig{
		Enable: true, Window: 600, MaxProbe: 8, MaxAttack: 3, MaxNotFound: 60,
		MaxRequests: 0, BanMinutes: 1440, Whitelist: []string{}, Keywords: []string{},
	}
	if err := v.Struct(cfg); err != nil {
		t.Fatalf("defaults rejected: %v", err)
	}
	cfg.Whitelist, cfg.Keywords = nil, nil
	if err := v.Struct(cfg); err != nil {
		t.Fatalf("nil lists rejected: %v", err)
	}
}
