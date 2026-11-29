package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"timecapsule/internal/crypto"
	"timecapsule/internal/domain"
	"timecapsule/internal/repository"
	"timecapsule/internal/service"
	"timecapsule/internal/worker"
)

type createRequest struct {
	Message      string    `json:"message"`
	UnlockAt     time.Time `json:"unlock_at"`
	HeartbeatSec int       `json:"heartbeat_sec"`
	ConditionURL string    `json:"condition_url"`
	IsPublic     bool      `json:"is_public"`
	WebhookURL   string    `json:"webhook_url"`
}

func main() {
	ctx := context.Background()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:koikoi78_A@localhost:5432/capsules?sslmode=disable"
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatal("open db:", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatal("ping db:", err)
	}

	repo := repository.NewPostgresRepo(db)
	if err := repo.EnsureSchema(ctx); err != nil {
		log.Fatal("init schema:", err)
	}

	masterKey := []byte("0123456789abcdef0123456789abcdef") // 32 bytes for AES-256
	cipher := crypto.NewCipher(masterKey)
	svc := service.NewCapsuleService(repo, cipher)

	unlocker := worker.NewUnlocker(svc, 5*time.Second)
	go unlocker.Run(ctx)

	mux := http.NewServeMux()

	mux.HandleFunc("POST /capsule", func(w http.ResponseWriter, r *http.Request) {
		var req createRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}

		c, err := svc.Create(r.Context(), domain.CreateInput{
			Message:      req.Message,
			UnlockAt:     req.UnlockAt,
			HeartbeatSec: req.HeartbeatSec,
			ConditionURL: req.ConditionURL,
			IsPublic:     req.IsPublic,
			WebhookURL:   req.WebhookURL,
		})
		if errors.Is(err, service.ErrInvalidInput) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":        c.ID,
			"unlock_at": c.UnlockAt,
		})
	})

	mux.HandleFunc("POST /capsule/{id}/ping", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		now, err := svc.Ping(r.Context(), id)
		if errors.Is(err, domain.ErrNotFound) {
			http.Error(w, "capsule not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, domain.ErrAlreadyUnlocked) {
			http.Error(w, "capsule already unlocked", http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":           id,
			"last_ping_at": now,
		})
	})

	mux.HandleFunc("GET /capsule/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		view, err := svc.GetByID(r.Context(), id)
		if errors.Is(err, domain.ErrNotFound) {
			http.Error(w, "capsule not found", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(view)
	})

	mux.HandleFunc("GET /capsules/public", func(w http.ResponseWriter, r *http.Request) {
		list, err := svc.ListPublic(r.Context())
		if err != nil {
			http.Error(w, "db error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(list)
	})

	fmt.Println("Server started on http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}