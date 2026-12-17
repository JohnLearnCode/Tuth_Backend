package identity

import "testing"

func TestDeviceKeySignAndVerify(t *testing.T) {
	pub, priv, err := GenerateDeviceKey()
	if err != nil {
		t.Fatalf("GenerateDeviceKey() error = %v", err)
	}

	encoded := EncodePublicKey(pub)
	decoded, err := DecodePublicKey(encoded)
	if err != nil {
		t.Fatalf("DecodePublicKey() error = %v", err)
	}
	if KeyFingerprint(decoded) != KeyFingerprint(pub) {
		t.Fatal("decoded public key fingerprint mismatch")
	}
	if len(KeyFingerprint(pub)) != 64 {
		t.Fatalf("fingerprint length = %d, want 64", len(KeyFingerprint(pub)))
	}

	nonce := []byte("one-time-nonce")
	sig := SignChallenge(priv, nonce)
	if !VerifyChallenge(decoded, nonce, sig) {
		t.Fatal("expected signature to verify")
	}
	if VerifyChallenge(decoded, []byte("other-nonce"), sig) {
		t.Fatal("expected signature to fail for different nonce")
	}
	if _, err := DecodePublicKey("not-a-valid-key"); err == nil {
		t.Fatal("expected error for invalid encoded key")
	}
}
