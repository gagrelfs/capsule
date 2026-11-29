package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"timecapsule/internal/crypto"
	"timecapsule/internal/domain"
	"timecapsule/internal/repository"
)

var ErrInvalidInput = errors.New("message and unlock_at or heartbeat_sec required")

type CapsuleService struct {
	repo       *repository.PostgresRepo
	cipher     *crypto.Cipher
	httpClient *http.Client
	hookClient *http.Client
}

func NewCapsuleService(repo *repository.PostgresRepo, cipher *crypto.Cipher) *CapsuleService {
	return &CapsuleService{
		repo:       repo,
		cipher:     cipher,
		httpClient: &http.Client{Timeout: 5 * time.Second},
		hookClient: &http.Client{Timeout: 10 * time.Second},
	}
}

func (s *CapsuleService) Create(ctx context.Context, in domain.CreateInput) (domain.Capsule, error) {
	if in.Message == "" || (in.UnlockAt.IsZero() && in.HeartbeatSec <= 0) {
		return domain.Capsule{}, ErrInvalidInput
	}

	ct, nonce, err := s.cipher.Encrypt(in.Message)
	if err != nil {
		return domain.Capsule{}, err
	}

	now := time.Now().UTC()
	var lastPing time.Time
	if in.HeartbeatSec > 0 {
		lastPing = now
	}

	c := domain.Capsule{
		ID:           fmt.Sprintf("cap_%d", now.UnixNano()),
		Ciphertext:   ct,
		Nonce:        nonce,
		UnlockAt:     in.UnlockAt.UTC(),
		HeartbeatSec: in.HeartbeatSec,
		LastPingAt:   lastPing,
		ConditionURL: in.ConditionURL,
		IsPublic:     in.IsPublic,
		WebhookURL:   in.WebhookURL,
		Delivered:    false,
	}

	if err := s.repo.Create(ctx, c); err != nil {
		return domain.Capsule{}, err
	}
	return c, nil
}

func (s *CapsuleService) Ping(ctx context.Context, id string) (time.Time, error) {
	now := time.Now().UTC()
	if err := s.repo.Ping(ctx, id, now); err != nil {
		return time.Time{}, err
	}
	return now, nil
}

func (s *CapsuleService) GetByID(ctx context.Context, id string) (domain.CapsuleView, error) {
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.CapsuleView{}, err
	}
	return s.toView(c)
}

func (s *CapsuleService) ListPublic(ctx context.Context) ([]domain.CapsuleView, error) {
	list, err := s.repo.ListPublic(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.CapsuleView, 0, len(list))
	for _, c := range list {
		v, err := s.toView(c)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *CapsuleService) toView(c domain.Capsule) (domain.CapsuleView, error) {
	if !c.Delivered {
		return domain.CapsuleView{
			ID:       c.ID,
			Status:   "locked",
			UnlockAt: c.UnlockAt,
		}, nil
	}
	msg, err := s.cipher.Decrypt(c.Ciphertext, c.Nonce)
	if err != nil {
		return domain.CapsuleView{}, err
	}
	return domain.CapsuleView{
		ID:       c.ID,
		Status:   "unlocked",
		UnlockAt: c.UnlockAt,
		Message:  msg,
	}, nil
}

func (s *CapsuleService) ProcessDue(ctx context.Context) error {
	pending, err := s.repo.FindPending(ctx)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, c := range pending {
		if !isReadyToUnlock(c, now) || !s.conditionMet(ctx, c.ConditionURL) {
			continue
		}

		msg, err := s.cipher.Decrypt(c.Ciphertext, c.Nonce)
		if err != nil {
			log.Println("Decoding Error:", c.ID, err)
			continue
		}

		fmt.Printf("[UNLOCKED] Capsule %s: %s\n", c.ID, msg)

		if err := s.sendWebhook(ctx, c.WebhookURL, c.ID, msg, c.UnlockAt); err != nil {
			log.Println("Error Webhook:", err)
			continue
		}

		if err := s.repo.MarkDelivered(ctx, c.ID); err != nil {
			log.Println("update delivered error:", err)
		}
	}
	return nil
}

func isReadyToUnlock(c domain.Capsule, now time.Time) bool {
	if c.Delivered {
		return false
	}
	if c.HeartbeatSec > 0 && !c.LastPingAt.IsZero() {
		return now.Sub(c.LastPingAt) >= time.Duration(c.HeartbeatSec)*time.Second
	}
	return !c.UnlockAt.IsZero() && !now.Before(c.UnlockAt)
}

func (s *CapsuleService) conditionMet(ctx context.Context, conditionURL string) bool {
	if conditionURL == "" {
		return true
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conditionURL, nil)
	if err != nil {
		return false
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func (s *CapsuleService) sendWebhook(ctx context.Context, webhookURL, id, msg string, unlockAt time.Time) error {
	if webhookURL == "" {
		return nil
	}
	payload, err := json.Marshal(map[string]any{
		"id":        id,
		"message":   msg,
		"unlock_at": unlockAt,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.hookClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected status: %d", resp.StatusCode)
	}
	return nil
}