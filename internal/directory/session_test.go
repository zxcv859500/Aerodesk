package directory

import (
	"crypto/ed25519"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
)

func TestSessionSigningKeyPersistsOutsideDirectoryState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory.json")
	first, err := Open(path, testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	firstPublicKey := first.SessionPublicKey()
	second, err := Open(path, testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	if got := second.SessionPublicKey(); string(got) != string(firstPublicKey) {
		t.Fatal("session signing public key changed after reopening the directory")
	}
	keyPath := path + ".session-key"
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("separate session key file is missing: %v", err)
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateSessionKeyPermissions(keyPath, info); err != nil {
		t.Fatalf("session signing key permissions are unsafe: %v", err)
	}
}

func TestActiveHostSessionsRecoversOnlyLiveApprovedHostGrants(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	hostPublic, hostPrivate := testKeys(t)
	otherPublic, _ := testKeys(t)
	hostID := deviceID(hostPublic)
	otherHostID := deviceID(otherPublic)
	activePairID := testID(t)
	expiredPairID := testID(t)
	activeID := testID(t)
	expiredID := testID(t)
	otherHostSessionID := testID(t)
	clientID := strings.Repeat("ab", 32)
	service := &Service{
		now: func() time.Time { return now },
		data: state{
			Hosts: map[string]hostRecord{
				hostID:      {PublicKey: base64.RawStdEncoding.EncodeToString(hostPublic)},
				otherHostID: {PublicKey: base64.RawStdEncoding.EncodeToString(otherPublic)},
			},
			Pairings: map[string]pairing{
				activePairID:  {ID: activePairID, HostID: hostID, ClientID: clientID, State: "approved"},
				expiredPairID: {ID: expiredPairID, HostID: hostID, ClientID: clientID, State: "approved"},
			},
		},
		sessions: map[string]*sessionRecord{
			activeID: {
				SessionID: activeID, PairID: activePairID, HostID: hostID, ClientID: clientID,
				State: "approved", ExpiresAt: now.Add(time.Minute), HostAuthorization: "signed-host-grant",
			},
			expiredID: {
				SessionID: expiredID, PairID: expiredPairID, HostID: hostID, ClientID: clientID,
				State: "approved", ExpiresAt: now.Add(-time.Second), HostAuthorization: "expired-grant",
			},
			otherHostSessionID: {
				SessionID: otherHostSessionID, PairID: activePairID, HostID: otherHostID, ClientID: clientID,
				State: "approved", ExpiresAt: now.Add(time.Minute), HostAuthorization: "other-host-grant",
			},
		},
		seenSessionRequests: map[string]time.Time{},
	}
	server := httptest.NewServer(service.Handler())
	defer server.Close()

	requestID := testID(t)
	issuedAt := now.Unix()
	signature := ed25519.Sign(hostPrivate, SigningMessage(
		"session-active", hostID, requestID, intString(issuedAt),
	))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/sessions/active", map[string]any{
		"hostId": hostID, "requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusOK || response["hostId"] != hostID {
		t.Fatalf("active session recovery status %d: %v", status, response)
	}
	sessions, ok := response["sessions"].([]any)
	if !ok || len(sessions) != 1 {
		t.Fatalf("recovery exposed unexpected sessions: %v", response["sessions"])
	}
	recovered, ok := sessions[0].(map[string]any)
	if !ok || recovered["sessionId"] != activeID || recovered["pairId"] != activePairID ||
		recovered["authorization"] != "signed-host-grant" {
		t.Fatalf("recovery returned the wrong active host grant: %v", sessions[0])
	}

	wrongRequestID := testID(t)
	wrongSignature := ed25519.Sign(hostPrivate, SigningMessage(
		"session-pending", hostID, wrongRequestID, intString(issuedAt),
	))
	status, _ = postJSON(t, server.Client(), server.URL+"/v1/sessions/active", map[string]any{
		"hostId": hostID, "requestId": wrongRequestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(wrongSignature),
	}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("active session recovery accepted a signature for another endpoint: %d", status)
	}

}

func TestSweepExpiresPendingSessionAndReleasesHost(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	challenge := sessionauth.ApprovalChallenge{
		SessionID: "11111111111111111111111111111111",
		State:     "pending",
	}
	item := &sessionRecord{
		SessionID: "11111111111111111111111111111111",
		HostID:    "2222222222222222222222222222222222222222222222222222222222222222",
		CreatedAt: now.Add(-time.Minute), ExpiresAt: now.Add(-time.Second), State: "pending",
		HostNonce:     "3333333333333333333333333333333333333333333333333333333333333333",
		HostChallenge: challenge, HostAuthorization: "stale host grant",
		ClientAuthorization: "stale viewer grant",
	}
	service := &Service{
		now:                 func() time.Time { return now },
		sessionChallenges:   map[string]sessionChallenge{},
		sessions:            map[string]*sessionRecord{item.SessionID: item},
		seenSessionRequests: map[string]time.Time{},
	}

	service.sweepSessionsLocked(now)
	if item.State != "expired" || item.HostNonce != "" || item.HostChallenge != (sessionauth.ApprovalChallenge{}) ||
		item.HostAuthorization != "" || item.ClientAuthorization != "" {
		t.Fatalf("expired pending session retained approval or credentials: %+v", item)
	}
	if service.hostHasActiveSessionLocked(item.HostID, now) {
		t.Fatal("expired pending request kept host busy")
	}
}
