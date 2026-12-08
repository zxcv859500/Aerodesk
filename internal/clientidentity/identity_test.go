package clientidentity

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestIdentityMatchesEd25519SeedAndDirectoryDeviceID(t *testing.T) {
	seed, err := hex.DecodeString("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := identityFromSeed(seed)
	if err != nil {
		t.Fatal(err)
	}

	const wantPublicKey = "d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a"
	if got := hex.EncodeToString(identity.PublicKey()); got != wantPublicKey {
		t.Fatalf("public key = %s, want %s", got, wantPublicKey)
	}
	if got := identity.DeviceID(); len(got) != 64 {
		t.Fatalf("device ID length = %d, want 64", len(got))
	}
	digest := sha256.Sum256(identity.PublicKey())
	if got, want := identity.DeviceID(), hex.EncodeToString(digest[:]); got != want {
		t.Fatalf("device ID = %s, want SHA-256(public key) %s", got, want)
	}
	const wantSignature = "e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b"
	signature := identity.Sign(nil)
	if got := hex.EncodeToString(signature); got != wantSignature {
		t.Fatalf("signature = %s, want RFC 8032 Ed25519 vector %s", got, wantSignature)
	}
	if !ed25519.Verify(identity.PublicKey(), nil, signature) {
		t.Fatal("identity signature did not verify")
	}
}

func TestIdentityRejectsInvalidSeedLength(t *testing.T) {
	if _, err := identityFromSeed(make([]byte, ed25519.SeedSize-1)); err != ErrInvalidSeed {
		t.Fatalf("identityFromSeed error = %v, want ErrInvalidSeed", err)
	}
}
