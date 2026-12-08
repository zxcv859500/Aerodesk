package sessionauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func testKeys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return publicKey, privateKey
}

func sampleClaims(now time.Time, audience string) Claims {
	return Claims{
		Version: 1, Audience: audience, SessionID: strings.Repeat("1", 32),
		ClientID: strings.Repeat("2", 64), HostID: strings.Repeat("3", 64), PairID: strings.Repeat("4", 32),
		ClientNonce: strings.Repeat("5", 64), ServerNonce: strings.Repeat("6", 64), HostNonce: strings.Repeat("7", 64),
		Approval: "approved", IssuedAt: now.Unix(), ExpiresAt: now.Add(10 * time.Minute).Unix(),
	}
}

func TestAuthorizationAudienceAndClaimsAreBound(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	claims := sampleClaims(now, "host")
	token, err := Sign(privateKey, claims)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(publicKey, token, "host", now)
	if err != nil || verified != claims {
		t.Fatalf("Verify() = (%+v, %v), want %+v", verified, err, claims)
	}
	if _, err := Verify(publicKey, token, "viewer", now); !errorsIsInvalid(err) {
		t.Fatalf("wrong audience accepted: %v", err)
	}
	if _, err := Verify(publicKey, token, "host", now.Add(11*time.Minute)); !errorsIsInvalid(err) {
		t.Fatalf("expired grant accepted: %v", err)
	}

	mutations := map[string]struct {
		apply          func(*Claims)
		verifyAudience string
	}{
		"audience":     {func(c *Claims) { c.Audience = "viewer" }, "viewer"},
		"session ID":   {func(c *Claims) { c.SessionID = strings.Repeat("8", 32) }, "host"},
		"client ID":    {func(c *Claims) { c.ClientID = strings.Repeat("8", 64) }, "host"},
		"host ID":      {func(c *Claims) { c.HostID = strings.Repeat("8", 64) }, "host"},
		"pair ID":      {func(c *Claims) { c.PairID = strings.Repeat("8", 32) }, "host"},
		"client nonce": {func(c *Claims) { c.ClientNonce = strings.Repeat("8", 64) }, "host"},
		"server nonce": {func(c *Claims) { c.ServerNonce = strings.Repeat("8", 64) }, "host"},
		"host nonce":   {func(c *Claims) { c.HostNonce = strings.Repeat("8", 64) }, "host"},
		"approval":     {func(c *Claims) { c.Approval = "denied" }, "host"},
		"issued at":    {func(c *Claims) { c.IssuedAt++ }, "host"},
		"expires at":   {func(c *Claims) { c.ExpiresAt++ }, "host"},
	}
	for name, mutation := range mutations {
		t.Run(name, func(t *testing.T) {
			parts := strings.Split(token, ".")
			payload, err := base64.RawURLEncoding.DecodeString(parts[0])
			if err != nil {
				t.Fatal(err)
			}
			var altered Claims
			if err := json.Unmarshal(payload, &altered); err != nil {
				t.Fatal(err)
			}
			mutation.apply(&altered)
			changed, err := json.Marshal(altered)
			if err != nil {
				t.Fatal(err)
			}
			parts[0] = base64.RawURLEncoding.EncodeToString(changed)
			if _, err := Verify(publicKey, strings.Join(parts, "."), mutation.verifyAudience, now); !errorsIsInvalid(err) {
				t.Fatalf("altered claim accepted: %v", err)
			}
		})
	}

	parts := strings.Split(token, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[1])
	sig[0] ^= 0xff
	parts[1] = base64.RawURLEncoding.EncodeToString(sig)
	if _, err := Verify(publicKey, strings.Join(parts, "."), "host", now); !errorsIsInvalid(err) {
		t.Fatalf("forged signature accepted: %v", err)
	}
}

func TestAuthorizationRejectsInvalidLifetimeAndAudience(t *testing.T) {
	_, privateKey := testKeys(t)
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	for name, mutate := range map[string]func(*Claims){
		"invalid audience": func(c *Claims) { c.Audience = "admin" },
		"not approved":     func(c *Claims) { c.Approval = "pending" },
		"long lifetime":    func(c *Claims) { c.ExpiresAt = now.Add(2 * TokenLifetime).Unix() },
		"invalid session":  func(c *Claims) { c.SessionID = "not-a-session" },
		"missing nonce":    func(c *Claims) { c.HostNonce = "" },
	} {
		t.Run(name, func(t *testing.T) {
			claims := sampleClaims(now, "host")
			mutate(&claims)
			if _, err := Sign(privateKey, claims); !errorsIsInvalid(err) {
				t.Fatalf("Sign() error = %v, want invalid authorization", err)
			}
		})
	}
}

func TestApprovalChallengeSignatureBindsAllFields(t *testing.T) {
	publicKey, privateKey := testKeys(t)
	challenge := ApprovalChallenge{
		SessionID: strings.Repeat("1", 32), ClientID: strings.Repeat("2", 64),
		HostID: strings.Repeat("3", 64), PairID: strings.Repeat("4", 32),
		ClientNonce: strings.Repeat("5", 64), ServerNonce: strings.Repeat("6", 64),
		HostNonce: strings.Repeat("7", 64), State: "pending", ExpiresAt: time.Now().Add(time.Minute).Unix(),
	}
	signed, err := SignApprovalChallenge(privateKey, challenge)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyApprovalChallenge(publicKey, signed, time.Now()); err != nil {
		t.Fatalf("valid challenge rejected: %v", err)
	}
	for name, mutate := range map[string]func(*ApprovalChallenge){
		"session ID":   func(c *ApprovalChallenge) { c.SessionID = strings.Repeat("8", 32) },
		"client ID":    func(c *ApprovalChallenge) { c.ClientID = strings.Repeat("8", 64) },
		"host ID":      func(c *ApprovalChallenge) { c.HostID = strings.Repeat("8", 64) },
		"pair ID":      func(c *ApprovalChallenge) { c.PairID = strings.Repeat("8", 32) },
		"client nonce": func(c *ApprovalChallenge) { c.ClientNonce = strings.Repeat("8", 64) },
		"server nonce": func(c *ApprovalChallenge) { c.ServerNonce = strings.Repeat("8", 64) },
		"host nonce":   func(c *ApprovalChallenge) { c.HostNonce = strings.Repeat("8", 64) },
		"state":        func(c *ApprovalChallenge) { c.State = "approved" },
		"expiry":       func(c *ApprovalChallenge) { c.ExpiresAt++ },
	} {
		t.Run(name, func(t *testing.T) {
			altered := signed
			mutate(&altered)
			if err := VerifyApprovalChallenge(publicKey, altered, time.Now()); !errorsIsInvalid(err) {
				t.Fatalf("altered challenge accepted: %v", err)
			}
		})
	}
}

func errorsIsInvalid(err error) bool { return err == ErrInvalid }
