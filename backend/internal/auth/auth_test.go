package auth

import (
	"context"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("StrongPassword123!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	ok, err := VerifyPassword("StrongPassword123!", hash)
	if err != nil || !ok {
		t.Fatalf("expected password verification to succeed, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("WrongPassword123!", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail, ok=%v err=%v", ok, err)
	}

	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}
}

func TestContextAndRoleHelpers(t *testing.T) {
	ctx := context.Background()
	if _, ok := UserFromContext(ctx); ok {
		t.Fatal("expected empty context to have no user")
	}

	user := AuthenticatedUser{ID: 42, Email: "admin@macwelltechnologies.com", Name: "Admin", Role: RoleAdmin}
	ctx = ContextWithUser(ctx, user)
	got, ok := UserFromContext(ctx)
	if !ok || got.ID != 42 || got.Role != RoleAdmin {
		t.Fatalf("unexpected user from context: %+v ok=%v", got, ok)
	}

	if !HasRole(RoleEditor, RoleAdmin, RoleEditor) {
		t.Fatal("expected editor role match")
	}
	if HasRole(RoleViewer, RoleAdmin, RoleEditor) {
		t.Fatal("did not expect viewer role match")
	}
}
