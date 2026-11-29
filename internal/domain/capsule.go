package domain

import (
	"errors"
	"time"
)

var (
	ErrNotFound        = errors.New("capsule not found")
	ErrAlreadyUnlocked = errors.New("capsule already unlocked")
)

type Capsule struct {
	ID           string
	Ciphertext   string
	Nonce        string
	UnlockAt     time.Time
	HeartbeatSec int
	LastPingAt   time.Time
	ConditionURL string
	IsPublic     bool
	WebhookURL   string
	Delivered    bool
}

type CreateInput struct {
	Message      string
	UnlockAt     time.Time
	HeartbeatSec int
	ConditionURL string
	IsPublic     bool
	WebhookURL   string
}

type CapsuleView struct {
	ID       string    `json:"id"`
	Status   string    `json:"status"`
	UnlockAt time.Time `json:"unlock_at"`
	Message  string    `json:"message,omitempty"`
}