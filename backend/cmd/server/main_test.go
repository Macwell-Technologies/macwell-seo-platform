package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/auth"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/config"
	"github.com/Macwell-Technologies/macwell-seo-platform/backend/internal/db"
)

type fakeBootstrapStore struct {
	db.Store
	users []db.UserRecord
	logs  int
}

func (f *fakeBootstrapStore) CountUsers(ctx context.Context) (int64, error) {
	return int64(len(f.users)), nil
}

func (f *fakeBootstrapStore) CreateUser(ctx context.Context, email, name, passwordHash, role string) (db.UserRecord, error) {
	u := db.UserRecord{ID: uint64(len(f.users) + 1), Email: email, Name: name, PasswordHash: passwordHash, Role: role, IsActive: true, CreatedAt: time.Now()}
	f.users = append(f.users, u)
	return u, nil
}

func (f *fakeBootstrapStore) InsertActivityLog(ctx context.Context, actorUserID, siteID *uint64, action, entityType, entityID, ipAddr, detailsJSON string) error {
	f.logs++
	return nil
}

func TestRunBootstrapAdmin(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := &fakeBootstrapStore{}
	cfg := config.Config{
		BootstrapAdminEmail: "Admin@MacwellTechnologies.com",
		BootstrapAdminName:  "Platform Admin",
		BootstrapAdminPass:  "VeryStrongPass123!",
	}

	if err := runBootstrapAdmin(context.Background(), cfg, store, log); err != nil {
		t.Fatalf("expected bootstrap to succeed, got: %v", err)
	}
	if len(store.users) != 1 || store.users[0].Role != auth.RoleAdmin || store.users[0].Email != "admin@macwelltechnologies.com" {
		t.Fatalf("unexpected created user: %+v", store.users)
	}
	if store.logs != 1 {
		t.Fatalf("expected 1 activity log, got %d", store.logs)
	}

	// Second call when users exist must safely no-op.
	if err := runBootstrapAdmin(context.Background(), cfg, store, log); err != nil {
		t.Fatalf("expected idempotent skip, got: %v", err)
	}
	if len(store.users) != 1 {
		t.Fatalf("expected still 1 user, got %d", len(store.users))
	}
}
