// Package sessionauth defines server-signed, short-lived authorization for a
// paired native session. Tokens are audience-specific and never logged.
package sessionauth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
)

const (
	TokenLifetime = time.Hour
	maxTokenBytes = 4096
)

var ErrInvalid = errors.New("invalid session authorization")

// Claims is signed by the relay service and binds a grant to one approved
// pairing, one session, both peers, and all three fresh nonces.
type Claims struct {
	Version     int    `json:"version"`
	Audience    string `json:"audience"`
	SessionID   string `json:"sessionId"`
	ClientID    string `json:"clientId"`
	HostID      string `json:"hostId"`
	PairID      string `json:"pairId"`
	ClientNonce string `json:"clientNonce"`
	ServerNonce string `json:"serverNonce"`
	HostNonce   string `json:"hostNonce"`
	Approval    string `json:"approval"`
	IssuedAt    int64  `json:"issuedAt"`
	ExpiresAt   int64  `json:"expiresAt"`
}

// ApprovalChallenge is a server-signed, one-time challenge shown to the host
// before the host signs an approval or rejection decision.
type ApprovalChallenge struct {
	SessionID   string `json:"sessionId"`
	ClientID    string `json:"clientId"`
	HostID      string `json:"hostId"`
	PairID      string `json:"pairId"`
	ClientNonce string `json:"clientNonce"`
	ServerNonce string `json:"serverNonce"`
	HostNonce   string `json:"hostNonce"`
	State       string `json:"state"`
	ExpiresAt   int64  `json:"expiresAt"`
	Signature   string `json:"signature"`
}

func Sign(privateKey ed25519.PrivateKey, claims Claims) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize || !validClaims(claims) {
		return "", ErrInvalid
	}
	payload, err := json.Marshal(claims)
	if err != nil || len(payload) > maxTokenBytes {
		return "", ErrInvalid
	}
	signature := ed25519.Sign(privateKey, append([]byte("aerodesk-session-authorization-v1\n"), payload...))
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}

func Verify(publicKey ed25519.PublicKey, token, audience string, now time.Time) (Claims, error) {
	if len(publicKey) != ed25519.PublicKeySize || len(token) == 0 || len(token) > maxTokenBytes*2 {
		return Claims{}, ErrInvalid
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return Claims{}, ErrInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || len(payload) > maxTokenBytes || base64.RawURLEncoding.EncodeToString(payload) != parts[0] {
		return Claims{}, ErrInvalid
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(signature) != ed25519.SignatureSize || base64.RawURLEncoding.EncodeToString(signature) != parts[1] {
		return Claims{}, ErrInvalid
	}
	if !ed25519.Verify(publicKey, append([]byte("aerodesk-session-authorization-v1\n"), payload...), signature) {
		return Claims{}, ErrInvalid
	}
	var claims Claims
	decoder := json.NewDecoder(strings.NewReader(string(payload)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&claims); err != nil || !validClaims(claims) {
		return Claims{}, ErrInvalid
	}
	canonical, err := json.Marshal(claims)
	if err != nil || string(canonical) != string(payload) || claims.Audience != audience {
		return Claims{}, ErrInvalid
	}
	if claims.IssuedAt > now.Add(30*time.Second).Unix() || claims.ExpiresAt <= now.Unix() ||
		claims.ExpiresAt <= claims.IssuedAt || claims.ExpiresAt-claims.IssuedAt > int64(TokenLifetime/time.Second) {
		return Claims{}, ErrInvalid
	}
	return claims, nil
}

func SignApprovalChallenge(privateKey ed25519.PrivateKey, challenge ApprovalChallenge) (ApprovalChallenge, error) {
	if len(privateKey) != ed25519.PrivateKeySize || !validChallenge(challenge) {
		return ApprovalChallenge{}, ErrInvalid
	}
	challenge.Signature = base64.RawStdEncoding.EncodeToString(ed25519.Sign(privateKey, ChallengeMessage(challenge)))
	return challenge, nil
}

func VerifyApprovalChallenge(publicKey ed25519.PublicKey, challenge ApprovalChallenge, now time.Time) error {
	if challenge.ExpiresAt <= now.Unix() {
		return ErrInvalid
	}
	return VerifyApprovalChallengeSignature(publicKey, challenge)
}

// VerifyApprovalChallengeSignature checks the signed transcript without
// applying its expiry. Hosts use this only to retry an already submitted
// decision; the service still enforces expiry for a first decision.
func VerifyApprovalChallengeSignature(publicKey ed25519.PublicKey, challenge ApprovalChallenge) error {
	if len(publicKey) != ed25519.PublicKeySize || !validChallenge(challenge) {
		return ErrInvalid
	}
	signature, err := base64.RawStdEncoding.DecodeString(challenge.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize || base64.RawStdEncoding.EncodeToString(signature) != challenge.Signature ||
		!ed25519.Verify(publicKey, ChallengeMessage(challenge), signature) {
		return ErrInvalid
	}
	return nil
}

// DecisionMessage is signed by the host identity after it verifies the
// server-signed challenge. The server consumes each HostNonce exactly once.
func DecisionMessage(challenge ApprovalChallenge, decision string) []byte {
	return []byte(strings.Join([]string{
		"aerodesk-session-host-decision-v1", challenge.SessionID, challenge.ClientID,
		challenge.HostID, challenge.PairID, challenge.ClientNonce, challenge.ServerNonce,
		challenge.HostNonce, challenge.State, intString(challenge.ExpiresAt), decision,
	}, "\n"))
}

func ChallengeMessage(challenge ApprovalChallenge) []byte {
	return []byte(strings.Join([]string{
		"aerodesk-session-host-challenge-v1", challenge.SessionID, challenge.ClientID,
		challenge.HostID, challenge.PairID, challenge.ClientNonce, challenge.ServerNonce,
		challenge.HostNonce, challenge.State, intString(challenge.ExpiresAt),
	}, "\n"))
}

func validClaims(claims Claims) bool {
	return claims.Version == 1 && (claims.Audience == "host" || claims.Audience == "viewer") &&
		validHex(claims.SessionID, 16) && validHex(claims.ClientID, 32) &&
		validHex(claims.HostID, 32) && validHex(claims.PairID, 16) &&
		validHex(claims.ClientNonce, 32) && validHex(claims.ServerNonce, 32) &&
		validHex(claims.HostNonce, 32) && claims.Approval == "approved" &&
		claims.IssuedAt > 0 && claims.ExpiresAt > claims.IssuedAt &&
		claims.ExpiresAt-claims.IssuedAt <= int64(TokenLifetime/time.Second)
}

func validChallenge(challenge ApprovalChallenge) bool {
	return validHex(challenge.SessionID, 16) && validHex(challenge.ClientID, 32) &&
		validHex(challenge.HostID, 32) && validHex(challenge.PairID, 16) &&
		validHex(challenge.ClientNonce, 32) && validHex(challenge.ServerNonce, 32) &&
		validHex(challenge.HostNonce, 32) && challenge.State == "pending" &&
		challenge.ExpiresAt > 0
}

func validHex(value string, bytes int) bool {
	if len(value) != bytes*2 {
		return false
	}
	decoded, err := hex.DecodeString(value)
	return err == nil && hex.EncodeToString(decoded) == value
}

func intString(value int64) string {
	return strconv.FormatInt(value, 10)
}
