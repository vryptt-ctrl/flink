package auth

import "testing"

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	ok, err := VerifyPassword("secret123", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if !ok {
		t.Error("correct password should match")
	}

	ok, err = VerifyPassword("password-wrong", hash)
	if err != nil {
		t.Fatalf("VerifyPassword: %v", err)
	}
	if ok {
		t.Error("wrong password should not match")
	}
}

func TestPasswordHashUnique(t *testing.T) {
	first, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := HashPassword("secret123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if first == second {
		t.Error("hashes must differ due to random salt")
	}
}

func TestVerifyInvalidHash(t *testing.T) {
	if _, err := VerifyPassword("apa-saja", "bukan-hash-phc"); err == nil {
		t.Error("invalid hash format should return an error")
	}
}
