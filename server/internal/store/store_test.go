package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/binhy/binerp/server/internal/auth"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestMigrateAndSeedAdmin(t *testing.T) {
	db := openTestStore(t)
	ctx := context.Background()
	hash, err := auth.HashPassword("initial-password")
	if err != nil {
		t.Fatal(err)
	}
	created, err := db.SeedAdmin(ctx, "admin", hash)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected admin to be created")
	}
	created, err = db.SeedAdmin(ctx, "admin", hash)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("admin seed must be idempotent")
	}
	admin, err := db.AdminByUsername(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if admin.Username != "admin" || !admin.MustChangePassword {
		t.Fatalf("unexpected admin: %+v", admin)
	}
	if !auth.VerifyPassword(admin.PasswordHash, "initial-password") {
		t.Fatal("seed hash does not verify")
	}
}

func TestAdminSessionLifecycle(t *testing.T) {
	db := openTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashPassword("initial-password")
	if _, err := db.SeedAdmin(ctx, "admin", hash); err != nil {
		t.Fatal(err)
	}
	admin, _ := db.AdminByUsername(ctx, "admin")
	token := "session-token"
	tokenHash := auth.HashToken(token)
	if err := db.CreateAdminSession(ctx, admin.ID, tokenHash, "csrf", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	gotAdmin, session, err := db.AdminBySessionTokenHash(ctx, tokenHash)
	if err != nil {
		t.Fatal(err)
	}
	if gotAdmin.ID != admin.ID || session.CSRFToken != "csrf" {
		t.Fatalf("unexpected session: %+v %+v", gotAdmin, session)
	}
	if err := db.RevokeAdminSession(ctx, tokenHash); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.AdminBySessionTokenHash(ctx, tokenHash); err != ErrNotFound {
		t.Fatalf("expected revoked session to be not found, got %v", err)
	}
}

func TestReopenKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	first, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := auth.HashPassword("initial-password")
	if _, err := first.SeedAdmin(context.Background(), "admin", hash); err != nil {
		t.Fatal(err)
	}
	first.Close()

	second, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := second.AdminByUsername(context.Background(), "admin"); err != nil {
		t.Fatalf("admin not preserved: %v", err)
	}
}
