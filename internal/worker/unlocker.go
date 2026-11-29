package worker

import (
	"context"
	"log"
	"time"

	"timecapsule/internal/service"
)

type Unlocker struct {
	svc      *service.CapsuleService
	interval time.Duration
}

func NewUnlocker(svc *service.CapsuleService, interval time.Duration) *Unlocker {
	return &Unlocker{svc: svc, interval: interval}
}

func (u *Unlocker) Run(ctx context.Context) {
	ticker := time.NewTicker(u.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := u.svc.ProcessDue(ctx); err != nil {
				log.Println("db query error in worker:", err)
			}
		}
	}
}