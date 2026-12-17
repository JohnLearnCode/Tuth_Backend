package identity

import "testing"

func TestGenerateSecureToken(t *testing.T) {
	a, err := GenerateSecureToken()
	if err != nil {
		t.Fatalf("GenerateSecureToken() error = %v", err)
	}
	b, err := GenerateSecureToken()
	if err != nil {
		t.Fatalf("GenerateSecureToken() error = %v", err)
	}

	if len(a) != 64 {
		t.Fatalf("token length = %d, want 64", len(a))
	}
	if a == b {
		t.Fatal("expected two generated tokens to differ")
	}
}

func TestHashTokenDeterministic(t *testing.T) {
	h1 := HashToken("raw-token")
	h2 := HashToken("raw-token")

	if h1 != h2 {
		t.Fatal("HashToken must be deterministic")
	}
	if len(h1) != 64 {
		t.Fatalf("hash length = %d, want 64", len(h1))
	}
	if h1 == HashToken("other-token") {
		t.Fatal("different tokens must not produce the same hash")
	}
}
