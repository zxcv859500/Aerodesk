package directory

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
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

func TestApprovedNativeSessionExpiryClearsPairedGrantsAndAllowsFreshPendingRequest(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	service, err := Open(filepath.Join(t.TempDir(), "directory.json"), testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	hostPublic, hostPrivate := testKeys(t)
	clientPublic, clientPrivate := testKeys(t)
	hostID, clientID, pairID := deviceID(hostPublic), deviceID(clientPublic), testID(t)
	service.data.Hosts[hostID] = hostRecord{PublicKey: base64.RawStdEncoding.EncodeToString(hostPublic)}
	service.data.Pairings[pairID] = pairing{
		ID: pairID, HostID: hostID, ClientID: clientID,
		ClientKey: base64.RawStdEncoding.EncodeToString(clientPublic), State: "approved",
	}
	server := httptest.NewServer(service.Handler())
	defer server.Close()

	clientNonce := strings.Repeat("a", 64)
	requestID := testID(t)
	issuedAt := now.Unix()
	signature := ed25519.Sign(clientPrivate, SigningMessage(
		"session-challenge", pairID, clientID, clientNonce, requestID, intString(issuedAt),
	))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/sessions/challenge", map[string]any{
		"pairId": pairID, "clientId": clientID, "clientNonce": clientNonce,
		"requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create session challenge status %d: %v", status, response)
	}
	sessionID, serverNonce := response["sessionId"].(string), response["serverNonce"].(string)
	requestExpiresAt := int64(response["expiresAt"].(float64))
	requestID = testID(t)
	signature = ed25519.Sign(clientPrivate, SigningMessage(
		"session-request", sessionID, clientID, hostID, pairID, clientNonce, serverNonce,
		intString(requestExpiresAt), requestID,
	))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/request", map[string]any{
		"sessionId": sessionID, "pairId": pairID, "clientId": clientID, "hostId": hostID,
		"clientNonce": clientNonce, "serverNonce": serverNonce, "expiresAt": requestExpiresAt,
		"requestId": requestID, "signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusCreated || response["state"] != "pending" {
		t.Fatalf("create pending session status %d: %v", status, response)
	}

	requestID = testID(t)
	issuedAt = now.Unix()
	signature = ed25519.Sign(hostPrivate, SigningMessage("session-pending", hostID, requestID, intString(issuedAt)))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/pending", map[string]any{
		"hostId": hostID, "requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusOK {
		t.Fatalf("list pending sessions status %d: %v", status, response)
	}
	pending, ok := response["sessions"].([]any)
	if !ok || len(pending) != 1 {
		t.Fatalf("host received unexpected pending sessions: %v", response["sessions"])
	}
	challengeJSON, err := json.Marshal(pending[0])
	if err != nil {
		t.Fatal(err)
	}
	var approval sessionauth.ApprovalChallenge
	if err := json.Unmarshal(challengeJSON, &approval); err != nil {
		t.Fatal(err)
	}
	requestID = testID(t)
	hostSignature := ed25519.Sign(hostPrivate, sessionauth.DecisionMessage(approval, "approve"))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/decision", map[string]any{
		"requestId": requestID, "decision": "approve", "challenge": approval,
		"hostSignature": base64.RawStdEncoding.EncodeToString(hostSignature),
	}, "")
	if status != http.StatusOK || response["state"] != "approved" {
		t.Fatalf("approve native session status %d: %v", status, response)
	}
	hostAuthorization := response["authorization"].(string)
	hostClaims, err := sessionauth.Verify(service.SessionPublicKey(), hostAuthorization, "host", now)
	if err != nil {
		t.Fatalf("verify issued host grant: %v", err)
	}

	requestID = testID(t)
	issuedAt = now.Unix()
	signature = ed25519.Sign(clientPrivate, SigningMessage(
		"session-status", sessionID, pairID, clientID, requestID, intString(issuedAt),
	))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/status", map[string]any{
		"sessionId": sessionID, "pairId": pairID, "clientId": clientID,
		"requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusOK || response["state"] != "approved" {
		t.Fatalf("approved session status %d: %v", status, response)
	}
	viewerAuthorization, ok := response["authorization"].(string)
	if !ok {
		t.Fatalf("approved session status omitted viewer grant: %v", response)
	}
	viewerClaims, err := sessionauth.Verify(service.SessionPublicKey(), viewerAuthorization, "viewer", now)
	if err != nil {
		t.Fatalf("verify issued viewer grant: %v", err)
	}
	hostClaims.Audience, viewerClaims.Audience = "", ""
	if hostClaims != viewerClaims || hostClaims.ExpiresAt-hostClaims.IssuedAt != int64(sessionauth.TokenLifetime/time.Second) {
		t.Fatalf("paired grants did not share the approved session lifetime: host=%+v viewer=%+v", hostClaims, viewerClaims)
	}
	if !service.SessionActive(sessionID) {
		t.Fatal("approved session was inactive before its authorization expired")
	}
	service.mu.Lock()
	expiredRecord := service.sessions[sessionID]
	service.mu.Unlock()

	now = time.Unix(hostClaims.ExpiresAt, 0).UTC()
	if _, err := sessionauth.Verify(service.SessionPublicKey(), hostAuthorization, "host", now); err == nil {
		t.Fatal("host grant remained valid at its expiry")
	}
	if _, err := sessionauth.Verify(service.SessionPublicKey(), viewerAuthorization, "viewer", now); err == nil {
		t.Fatal("viewer grant remained valid at its expiry")
	}
	if service.SessionActive(sessionID) {
		t.Fatal("expired approved session remained active in the relay gate")
	}

	service.mu.Lock()
	if expiredRecord == nil || expiredRecord.State != "expired" || expiredRecord.HostNonce != "" ||
		expiredRecord.HostChallenge != (sessionauth.ApprovalChallenge{}) ||
		expiredRecord.HostAuthorization != "" || expiredRecord.ClientAuthorization != "" {
		service.mu.Unlock()
		t.Fatalf("expired session retained challenge or paired grants: %+v", expiredRecord)
	}
	if service.hostHasActiveSessionLocked(hostID, now) {
		service.mu.Unlock()
		t.Fatal("expired session kept the host busy")
	}
	service.mu.Unlock()

	requestID = testID(t)
	issuedAt = now.Unix()
	signature = ed25519.Sign(clientPrivate, SigningMessage(
		"session-status", sessionID, pairID, clientID, requestID, intString(issuedAt),
	))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/status", map[string]any{
		"sessionId": sessionID, "pairId": pairID, "clientId": clientID,
		"requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusNotFound {
		t.Fatalf("expired session status %d: %v", status, response)
	}
	if _, exists := response["authorization"]; exists {
		t.Fatalf("expired session status disclosed a viewer grant: %v", response)
	}

	freshClientNonce := strings.Repeat("9", 64)
	requestID = testID(t)
	issuedAt = now.Unix()
	signature = ed25519.Sign(clientPrivate, SigningMessage(
		"session-challenge", pairID, clientID, freshClientNonce, requestID, intString(issuedAt),
	))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/challenge", map[string]any{
		"pairId": pairID, "clientId": clientID, "clientNonce": freshClientNonce,
		"requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create fresh session challenge status %d: %v", status, response)
	}
	freshSessionID, freshServerNonce := response["sessionId"].(string), response["serverNonce"].(string)
	freshRequestExpiresAt := int64(response["expiresAt"].(float64))
	requestID = testID(t)
	issuedAt = now.Unix()
	signature = ed25519.Sign(clientPrivate, SigningMessage(
		"session-request", freshSessionID, clientID, hostID, pairID, freshClientNonce, freshServerNonce,
		intString(freshRequestExpiresAt), requestID,
	))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/request", map[string]any{
		"sessionId": freshSessionID, "pairId": pairID, "clientId": clientID, "hostId": hostID,
		"clientNonce": freshClientNonce, "serverNonce": freshServerNonce, "expiresAt": freshRequestExpiresAt,
		"requestId": requestID, "signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusCreated || response["state"] != "pending" || response["sessionId"] != freshSessionID {
		t.Fatalf("expired session prevented a fresh pending request: %d %v", status, response)
	}

	requestID = testID(t)
	issuedAt = now.Unix()
	signature = ed25519.Sign(hostPrivate, SigningMessage("session-pending", hostID, requestID, intString(issuedAt)))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/sessions/pending", map[string]any{
		"hostId": hostID, "requestId": requestID, "issuedAt": issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusOK {
		t.Fatalf("list fresh pending session status %d: %v", status, response)
	}
	freshPending, ok := response["sessions"].([]any)
	if !ok || len(freshPending) != 1 {
		t.Fatalf("host did not receive exactly one fresh pending session: %v", response["sessions"])
	}
	challengeJSON, err = json.Marshal(freshPending[0])
	if err != nil {
		t.Fatal(err)
	}
	var freshApproval sessionauth.ApprovalChallenge
	if err := json.Unmarshal(challengeJSON, &freshApproval); err != nil {
		t.Fatal(err)
	}
	if freshApproval.SessionID != freshSessionID || freshApproval.State != "pending" {
		t.Fatalf("host received unexpected fresh session challenge: %+v", freshApproval)
	}
}
