package crypto

import (
	"bytes"
	"testing"
)

func TestEncryptDecryptGCM(t *testing.T) {
	key, err := ParseHexKey("aabbccddeeff00112233445566778899aabbccddeeff00112233445566778899")
	if err != nil {
		t.Fatalf("ParseHexKey failed: %v", err)
	}

	secret := []byte("oauth-refresh-token-example")
	enc1, err := EncryptGCM(key, secret)
	if err != nil {
		t.Fatalf("EncryptGCM failed: %v", err)
	}
	enc2, err := EncryptGCM(key, secret)
	if err != nil {
		t.Fatalf("second EncryptGCM failed: %v", err)
	}
	if enc1 == enc2 {
		t.Fatal("expected random nonces to produce distinct ciphertexts")
	}

	dec, err := DecryptGCM(key, enc1)
	if err != nil {
		t.Fatalf("DecryptGCM failed: %v", err)
	}
	if !bytes.Equal(dec, secret) {
		t.Fatalf("decrypted mismatch: got %q, want %q", dec, secret)
	}

	// Tampered ciphertext must fail authentication.
	tampered := enc1[:len(enc1)-2] + "AA"
	if _, err := DecryptGCM(key, tampered); err == nil {
		t.Fatal("expected error for tampered ciphertext")
	}
}

func TestGenerateRandomTokenAndHash(t *testing.T) {
	tok1, err := GenerateRandomToken(32)
	if err != nil {
		t.Fatalf("GenerateRandomToken failed: %v", err)
	}
	tok2, err := GenerateRandomToken(32)
	if err != nil {
		t.Fatalf("second GenerateRandomToken failed: %v", err)
	}
	if tok1 == tok2 || len(tok1) != 64 {
		t.Fatalf("unexpected tokens: %q vs %q", tok1, tok2)
	}
	if len(HashTokenSHA256(tok1)) != 64 {
		t.Fatal("expected 64-char SHA-256 digest")
	}
}
