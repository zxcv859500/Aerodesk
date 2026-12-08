package directory

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testHostKey = "test-only-host-registration-key-32-bytes"

func testKeys(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return publicKey, privateKey
}

func testID(t *testing.T) string {
	t.Helper()
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(value)
}

func testCode(t *testing.T) string {
	t.Helper()
	value := make([]byte, 24)
	if _, err := rand.Read(value); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(value)
}

func postJSON(t *testing.T, client *http.Client, url string, body any, bearer string) (int, map[string]any) {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, url, strings.NewReader(string(payload)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if len(data) != 0 {
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("decode response %q: %v", data, err)
		}
	}
	return response.StatusCode, decoded
}

func openTestService(t *testing.T, path string, now time.Time) (*Service, *httptest.Server) {
	t.Helper()
	service, err := Open(path, testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	server := httptest.NewServer(service.Handler())
	t.Cleanup(server.Close)
	return service, server
}

func registerTestHost(t *testing.T, server *httptest.Server, publicKey ed25519.PublicKey, privateKey ed25519.PrivateKey) string {
	t.Helper()
	requestID := testID(t)
	encodedKey := base64.RawStdEncoding.EncodeToString(publicKey)
	id := deviceID(publicKey)
	signature := ed25519.Sign(privateKey, SigningMessage("bootstrap-host", requestID, id))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/hosts/bootstrap", map[string]string{
		"publicKey": encodedKey,
		"requestId": requestID,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, testHostKey)
	if status != http.StatusCreated {
		t.Fatalf("bootstrap status %d: %v", status, response)
	}
	return response["hostId"].(string)
}

func createTestInvitation(t *testing.T, server *httptest.Server, hostID string, hostPrivate ed25519.PrivateKey, now time.Time, code string, requestID string, expiry time.Time) {
	t.Helper()
	expiresAt := expiry.Unix()
	signature := ed25519.Sign(hostPrivate, SigningMessage("create-invitation", hostID, requestID, code, intString(expiresAt)))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/pairings", map[string]any{
		"hostId":    hostID,
		"requestId": requestID,
		"code":      code,
		"expiresAt": expiresAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("create invitation status %d: %v (now %s)", status, response, now)
	}
}

func intString(value int64) string { return strconv.FormatInt(value, 10) }

func redeemTestInvitation(t *testing.T, server *httptest.Server, hostID string, hostPublic ed25519.PublicKey, code string, clientPublic ed25519.PublicKey, clientPrivate ed25519.PrivateKey) (string, string) {
	t.Helper()
	clientID := deviceID(clientPublic)
	requestID := testID(t)
	signature := ed25519.Sign(clientPrivate, SigningMessage("redeem-invitation", requestID, code, clientID))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/pairings/redeem", map[string]string{
		"code":            code,
		"clientPublicKey": base64.RawStdEncoding.EncodeToString(clientPublic),
		"requestId":       requestID,
		"signature":       base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("redeem status %d: %v", status, response)
	}
	if response["hostId"] != hostID || response["clientId"] != clientID || response["state"] != "pending" {
		t.Fatalf("unexpected redemption response: %v", response)
	}
	if response["hostPublicKey"] != base64.RawStdEncoding.EncodeToString(hostPublic) {
		t.Fatalf("host public key mismatch: %v", response)
	}
	inviteRequestID := response["hostInvitationRequestId"].(string)
	expiry, err := time.Parse(time.RFC3339Nano, response["hostInvitationExpiresAt"].(string))
	if err != nil {
		t.Fatal(err)
	}
	inviteSignature, err := base64.RawStdEncoding.DecodeString(response["hostInvitationSignature"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(hostPublic, SigningMessage("create-invitation", hostID, inviteRequestID, code, intString(expiry.Unix())), inviteSignature) {
		t.Fatal("host invitation signature is not verifiable by the client")
	}
	return response["pairId"].(string), clientID
}

func hostTransition(t *testing.T, server *httptest.Server, operation, hostID, pairID string, privateKey ed25519.PrivateKey) {
	t.Helper()
	requestID := testID(t)
	signature := ed25519.Sign(privateKey, SigningMessage("pairing-"+operation, hostID, pairID, requestID))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/pairings/"+operation, map[string]string{
		"hostId":    hostID,
		"pairId":    pairID,
		"requestId": requestID,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusOK {
		t.Fatalf("%s status %d: %v", operation, status, response)
	}
}

func TestPairingLifecyclePersistsApprovalAndRevocation(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "directory.json")
	hostPublic, hostPrivate := testKeys(t)
	clientPublic, clientPrivate := testKeys(t)
	service, server := openTestService(t, path, now)
	hostID := registerTestHost(t, server, hostPublic, hostPrivate)
	code := testCode(t)
	inviteRequestID := testID(t)
	createTestInvitation(t, server, hostID, hostPrivate, now, code, inviteRequestID, now.Add(4*time.Minute))
	pairID, clientID := redeemTestInvitation(t, server, hostID, hostPublic, code, clientPublic, clientPrivate)
	secondClientPublic, secondClientPrivate := testKeys(t)
	secondRequestID := testID(t)
	secondProof := ed25519.Sign(secondClientPrivate, SigningMessage("redeem-invitation", secondRequestID, code, deviceID(secondClientPublic)))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/pairings/redeem", map[string]string{
		"code":            code,
		"clientPublicKey": base64.RawStdEncoding.EncodeToString(secondClientPublic),
		"requestId":       secondRequestID,
		"signature":       base64.RawStdEncoding.EncodeToString(secondProof),
	}, "")
	if status != http.StatusNotFound {
		t.Fatalf("reused invitation code status %d: %v", status, response)
	}
	wrongPublic, wrongPrivate := testKeys(t)
	_ = wrongPublic
	wrongRequestID := testID(t)
	wrongSignature := ed25519.Sign(wrongPrivate, SigningMessage("pairing-approve", hostID, pairID, wrongRequestID))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/pairings/approve", map[string]string{
		"hostId":    hostID,
		"pairId":    pairID,
		"requestId": wrongRequestID,
		"signature": base64.RawStdEncoding.EncodeToString(wrongSignature),
	}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("invalid host approval signature status %d: %v", status, response)
	}

	hostTransition(t, server, "approve", hostID, pairID, hostPrivate)
	statusRequestID := testID(t)
	statusSignature := ed25519.Sign(clientPrivate, SigningMessage("pairing-status", pairID, clientID, statusRequestID))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/pairings/status", map[string]string{
		"pairId":    pairID,
		"clientId":  clientID,
		"requestId": statusRequestID,
		"signature": base64.RawStdEncoding.EncodeToString(statusSignature),
	}, "")
	if status != http.StatusOK || response["state"] != "approved" {
		t.Fatalf("approved status %d: %v", status, response)
	}

	// Reopening the service proves that the public key directory and approval
	// survive a process restart without serializing either private key.
	server.Close()
	service, err := Open(path, testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	server = httptest.NewServer(service.Handler())
	t.Cleanup(server.Close)
	listRequestID := testID(t)
	listSignature := ed25519.Sign(hostPrivate, SigningMessage("list-devices", hostID, listRequestID))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/devices", map[string]string{
		"hostId":    hostID,
		"requestId": listRequestID,
		"signature": base64.RawStdEncoding.EncodeToString(listSignature),
	}, "")
	if status != http.StatusOK {
		t.Fatalf("list after restart status %d: %v", status, response)
	}
	devices := response["devices"].([]any)
	if len(devices) != 1 || devices[0].(map[string]any)["state"] != "approved" {
		t.Fatalf("pairing was not persisted: %v", response)
	}

	hostTransition(t, server, "revoke", hostID, pairID, hostPrivate)
	statusRequestID = testID(t)
	statusSignature = ed25519.Sign(clientPrivate, SigningMessage("pairing-status", pairID, clientID, statusRequestID))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/pairings/status", map[string]string{
		"pairId":    pairID,
		"clientId":  clientID,
		"requestId": statusRequestID,
		"signature": base64.RawStdEncoding.EncodeToString(statusSignature),
	}, "")
	if status != http.StatusOK || response["state"] != "revoked" {
		t.Fatalf("revoked status %d: %v", status, response)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(contents)
	if strings.Contains(text, testHostKey) || strings.Contains(text, base64.RawStdEncoding.EncodeToString(hostPrivate)) || strings.Contains(text, base64.RawStdEncoding.EncodeToString(clientPrivate)) {
		t.Fatal("directory file contains a secret credential or private key")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("directory file mode = %o, want 600", info.Mode().Perm())
		}
	}
	server.Close()
	service, err = Open(path, testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return now }
	server = httptest.NewServer(service.Handler())
	t.Cleanup(server.Close)
	statusRequestID = testID(t)
	statusSignature = ed25519.Sign(clientPrivate, SigningMessage("pairing-status", pairID, clientID, statusRequestID))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/pairings/status", map[string]string{
		"pairId":    pairID,
		"clientId":  clientID,
		"requestId": statusRequestID,
		"signature": base64.RawStdEncoding.EncodeToString(statusSignature),
	}, "")
	if status != http.StatusOK || response["state"] != "revoked" {
		t.Fatalf("revocation was not persisted: status %d: %v", status, response)
	}
}

func TestOpenMigratesLegacyReplayRecordsWithoutHostOwners(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory.json")
	requestID := testID(t)
	legacy := emptyState()
	legacy.RequestHosts = nil
	legacy.Requests[requestID] = time.Now().Add(requestLifetime)
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	service, err := Open(path, testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	if service.data.RequestHosts == nil {
		t.Fatal("legacy request-owner map was not initialized")
	}
	if _, ok := service.data.Requests[requestID]; !ok {
		t.Fatal("legacy replay entry was not preserved")
	}
}

func TestExpiredInvitationAndInvalidProofAreRejected(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	service, server := openTestService(t, filepath.Join(t.TempDir(), "directory.json"), now)
	hostPublic, hostPrivate := testKeys(t)
	clientPublic, clientPrivate := testKeys(t)
	hostID := registerTestHost(t, server, hostPublic, hostPrivate)
	code := testCode(t)
	createTestInvitation(t, server, hostID, hostPrivate, now, code, testID(t), now.Add(time.Second))
	invalidRequestID := testID(t)
	invalidProof := ed25519.Sign(clientPrivate, SigningMessage("redeem-invitation", invalidRequestID, "different-code", deviceID(clientPublic)))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/pairings/redeem", map[string]string{
		"code":            code,
		"clientPublicKey": base64.RawStdEncoding.EncodeToString(clientPublic),
		"requestId":       invalidRequestID,
		"signature":       base64.RawStdEncoding.EncodeToString(invalidProof),
	}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("invalid client proof status %d: %v", status, response)
	}

	service.now = func() time.Time { return now.Add(2 * time.Second) }
	expiredRequestID := testID(t)
	expiredProof := ed25519.Sign(clientPrivate, SigningMessage("redeem-invitation", expiredRequestID, code, deviceID(clientPublic)))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/pairings/redeem", map[string]string{
		"code":            code,
		"clientPublicKey": base64.RawStdEncoding.EncodeToString(clientPublic),
		"requestId":       expiredRequestID,
		"signature":       base64.RawStdEncoding.EncodeToString(expiredProof),
	}, "")
	if status != http.StatusNotFound {
		t.Fatalf("expired invitation status %d: %v", status, response)
	}
}

func TestInvitationExpiryIsRecheckedAfterWaitingForDirectoryLock(t *testing.T) {
	start := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	service, server := openTestService(t, filepath.Join(t.TempDir(), "directory.json"), start)
	hostPublic, hostPrivate := testKeys(t)
	hostID := registerTestHost(t, server, hostPublic, hostPrivate)

	var clock atomic.Int64
	clock.Store(start.Unix())
	readClock := make(chan struct{}, 2)
	service.now = func() time.Time {
		readClock <- struct{}{}
		return time.Unix(clock.Load(), 0).UTC()
	}
	expires := start.Add(4 * time.Minute)
	code := testCode(t)
	requestID := testID(t)
	expiresAt := expires.Unix()
	signature := ed25519.Sign(hostPrivate, SigningMessage("create-invitation", hostID, requestID, code, intString(expiresAt)))
	body, err := json.Marshal(map[string]any{
		"hostId": hostID, "requestId": requestID, "code": code,
		"expiresAt": expiresAt, "signature": base64.RawStdEncoding.EncodeToString(signature),
	})
	if err != nil {
		t.Fatal(err)
	}

	service.mu.Lock()
	response := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/v1/pairings", bytes.NewReader(body))
		service.Handler().ServeHTTP(recorder, request)
		response <- recorder
	}()
	<-readClock // The request passed its initial expiry check and is waiting for update's lock.
	clock.Store(expiresAt)
	service.mu.Unlock()

	recorder := <-response
	if recorder.Code != http.StatusGone {
		t.Fatalf("expired while waiting invitation status = %d, want %d: %s", recorder.Code, http.StatusGone, recorder.Body)
	}
	service.mu.Lock()
	defer service.mu.Unlock()
	if len(service.data.Invites) != 0 {
		t.Fatalf("expired invitation was persisted: %d entries", len(service.data.Invites))
	}
}

func TestDirectoryCapacityReservesRevocationAndPrunesRetainedEntries(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	hostID := strings.Repeat("a", 64)
	requests := make(map[string]time.Time, maxRequests+1)
	for i := 0; i < maxRequests-maxPairings; i++ {
		requests[fmt.Sprintf("%032x", i)] = now.Add(time.Hour)
	}
	state := emptyState()
	state.Requests = requests
	if err := checkCapacity(state, maxRequests-maxPairings, maxRequestsPerHost-maxPairingsHost); err != nil {
		t.Fatalf("state at ordinary request limit rejected: %v", err)
	}
	state.Requests[fmt.Sprintf("%032x", maxRequests)] = now.Add(time.Hour)
	if err := checkCapacity(state, maxRequests-maxPairings, maxRequestsPerHost-maxPairingsHost); err != errCapacity {
		t.Fatalf("ordinary request over limit error = %v, want capacity", err)
	}
	if err := checkCapacity(state, maxRequests, maxRequestsPerHost); err != nil {
		t.Fatalf("reserved revocation request rejected: %v", err)
	}
	for i := 0; len(state.Requests) <= maxRequests; i++ {
		state.Requests[fmt.Sprintf("%032x", 100000+i)] = now.Add(time.Hour)
	}
	if err := checkCapacity(state, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("request beyond hard limit error = %v, want capacity", err)
	}
	state.Requests = map[string]time.Time{}
	perHostRequests := emptyState()
	for i := 0; i < maxRequestsPerHost-maxPairingsHost; i++ {
		id := fmt.Sprintf("%032x", 200000+i)
		perHostRequests.Requests[id] = now.Add(time.Hour)
		perHostRequests.RequestHosts[id] = hostID
	}
	if err := checkCapacity(perHostRequests, maxRequests-maxPairings, maxRequestsPerHost-maxPairingsHost); err != nil {
		t.Fatalf("state at ordinary per-host request limit rejected: %v", err)
	}
	perHostRequests.Requests[fmt.Sprintf("%032x", 300000)] = now.Add(time.Hour)
	perHostRequests.RequestHosts[fmt.Sprintf("%032x", 300000)] = hostID
	if err := checkCapacity(perHostRequests, maxRequests-maxPairings, maxRequestsPerHost-maxPairingsHost); err != errCapacity {
		t.Fatalf("ordinary per-host request over limit error = %v, want capacity", err)
	}
	if err := checkCapacity(perHostRequests, maxRequests, maxRequestsPerHost); err != nil {
		t.Fatalf("per-host revocation reserve rejected: %v", err)
	}
	for i := len(perHostRequests.RequestHosts); i <= maxRequestsPerHost; i++ {
		id := fmt.Sprintf("%032x", 400000+i)
		perHostRequests.Requests[id] = now.Add(time.Hour)
		perHostRequests.RequestHosts[id] = hostID
	}
	if err := checkCapacity(perHostRequests, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("request beyond per-host hard limit error = %v, want capacity", err)
	}

	for i := 1; i <= maxPairingsHost+1; i++ {
		id := fmt.Sprintf("%032x", i)
		state.Pairings[id] = pairing{ID: id, HostID: hostID}
	}
	if err := checkCapacity(state, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("per-host pairing over limit error = %v, want capacity", err)
	}
	totalPairings := emptyState()
	for i := 0; i <= maxPairings; i++ {
		id := fmt.Sprintf("%032x", i)
		totalPairings.Pairings[id] = pairing{ID: id, HostID: fmt.Sprintf("%064x", i)}
	}
	if err := checkCapacity(totalPairings, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("total pairing over limit error = %v, want capacity", err)
	}
	hostLimit := emptyState()
	for i := 0; i <= maxHosts; i++ {
		hostLimit.Hosts[fmt.Sprintf("%064x", i)] = hostRecord{CreatedAt: now}
	}
	if err := checkCapacity(hostLimit, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("host over limit error = %v, want capacity", err)
	}
	inviteLimit := emptyState()
	for i := 0; i <= maxInvites; i++ {
		codeHash := fmt.Sprintf("%064x", i)
		inviteLimit.Invites[codeHash] = invitation{HostID: fmt.Sprintf("%064x", i), CodeHash: codeHash}
	}
	if err := checkCapacity(inviteLimit, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("invite over limit error = %v, want capacity", err)
	}
	perHostInvites := emptyState()
	for i := 0; i < maxInvitesPerHost; i++ {
		codeHash := fmt.Sprintf("%064x", i)
		perHostInvites.Invites[codeHash] = invitation{HostID: hostID, CodeHash: codeHash}
	}
	otherHostInvite := fmt.Sprintf("%064x", maxInvitesPerHost)
	perHostInvites.Invites[otherHostInvite] = invitation{HostID: strings.Repeat("b", 64), CodeHash: otherHostInvite}
	if err := checkCapacity(perHostInvites, maxRequests, maxRequestsPerHost); err != nil {
		t.Fatalf("other host invitation rejected at a host's invite limit: %v", err)
	}
	perHostInvites.Invites[fmt.Sprintf("%064x", maxInvitesPerHost+1)] = invitation{HostID: hostID, CodeHash: fmt.Sprintf("%064x", maxInvitesPerHost+1)}
	if err := checkCapacity(perHostInvites, maxRequests, maxRequestsPerHost); err != errCapacity {
		t.Fatalf("per-host invite over limit error = %v, want capacity", err)
	}

	old := now.Add(-pairingRetention - time.Hour)
	pruned := emptyState()
	pruned.Hosts[hostID] = hostRecord{CreatedAt: now.Add(-hostRetention - time.Hour)}
	pruned.Pairings["revoked"] = pairing{ID: "revoked", HostID: hostID, State: "revoked", UpdatedAt: old}
	pruned.Pairings["pending"] = pairing{ID: "pending", HostID: hostID, State: "pending", UpdatedAt: old}
	pruned.Pairings["approved"] = pairing{ID: "approved", HostID: hostID, State: "approved", UpdatedAt: old}
	pruneState(&pruned, now)
	if len(pruned.Pairings) != 1 || pruned.Pairings["approved"].ID != "approved" {
		t.Fatalf("retention should prune stale pending/revoked records and preserve approved records: %#v", pruned.Pairings)
	}
	if _, ok := pruned.Hosts[hostID]; !ok {
		t.Fatal("host with an approved pairing was pruned")
	}
}

func TestPerHostLimitsIsolateRequestsAndReserveRevocation(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	service, server := openTestService(t, filepath.Join(t.TempDir(), "directory.json"), now)
	firstHostPublic, firstHostPrivate := testKeys(t)
	secondHostPublic, secondHostPrivate := testKeys(t)
	clientPublic, clientPrivate := testKeys(t)
	firstHostID := registerTestHost(t, server, firstHostPublic, firstHostPrivate)
	secondHostID := registerTestHost(t, server, secondHostPublic, secondHostPrivate)
	code := testCode(t)
	createTestInvitation(t, server, firstHostID, firstHostPrivate, now, code, testID(t), now.Add(4*time.Minute))
	pairID, _ := redeemTestInvitation(t, server, firstHostID, firstHostPublic, code, clientPublic, clientPrivate)
	hostTransition(t, server, "approve", firstHostID, pairID, firstHostPrivate)

	service.mu.Lock()
	for i := 0; requestCountForHost(service.data, firstHostID) < maxRequestsPerHost-maxPairingsHost; i++ {
		requestID := fmt.Sprintf("%032x", 100000+i)
		if _, exists := service.data.Requests[requestID]; !exists {
			service.data.Requests[requestID] = now.Add(time.Hour)
			service.data.RequestHosts[requestID] = firstHostID
		}
	}
	service.mu.Unlock()

	secondRequestID := testID(t)
	secondCode := testCode(t)
	secondExpires := now.Add(4 * time.Minute).Unix()
	secondSignature := ed25519.Sign(secondHostPrivate, SigningMessage("create-invitation", secondHostID, secondRequestID, secondCode, intString(secondExpires)))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/pairings", map[string]any{
		"hostId": secondHostID, "requestId": secondRequestID, "code": secondCode,
		"expiresAt": secondExpires, "signature": base64.RawStdEncoding.EncodeToString(secondSignature),
	}, "")
	if status != http.StatusCreated {
		t.Fatalf("second host invitation at first host's request limit status = %d: %v", status, response)
	}

	requestID := testID(t)
	inviteCode := testCode(t)
	expiresAt := now.Add(4 * time.Minute).Unix()
	signature := ed25519.Sign(firstHostPrivate, SigningMessage("create-invitation", firstHostID, requestID, inviteCode, intString(expiresAt)))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/pairings", map[string]any{
		"hostId": firstHostID, "requestId": requestID, "code": inviteCode,
		"expiresAt": expiresAt, "signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusServiceUnavailable {
		t.Fatalf("first host write at its request limit status = %d, want 503: %v", status, response)
	}

	hostTransition(t, server, "revoke", firstHostID, pairID, firstHostPrivate)
	service.mu.Lock()
	defer service.mu.Unlock()
	if service.data.Pairings[pairID].State != "revoked" {
		t.Fatal("per-host reserved request capacity did not allow revocation")
	}
	secondHostInvites := 0
	for _, invite := range service.data.Invites {
		if invite.HostID == secondHostID {
			secondHostInvites++
		}
	}
	if secondHostInvites != 1 {
		t.Fatalf("second host invitation was not preserved, found %d", secondHostInvites)
	}
}

func requestCountForHost(d state, hostID string) int {
	count := 0
	for _, owner := range d.RequestHosts {
		if owner == hostID {
			count++
		}
	}
	return count
}

func TestPresenceTransitionsToOfflineAfterStaleHeartbeat(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	service, server := openTestService(t, filepath.Join(t.TempDir(), "directory.json"), now)
	hostPublic, hostPrivate := testKeys(t)
	hostID := registerTestHost(t, server, hostPublic, hostPrivate)
	requestID := testID(t)
	issuedAt := now.Unix()
	signature := ed25519.Sign(hostPrivate, SigningMessage("presence", hostID, requestID, intString(issuedAt)))
	status, response := postJSON(t, server.Client(), server.URL+"/v1/presence", map[string]any{
		"hostId":    hostID,
		"requestId": requestID,
		"issuedAt":  issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusOK || response["presence"] != "online" {
		t.Fatalf("heartbeat status %d: %v", status, response)
	}
	service.now = func() time.Time { return now.Add(presenceTTL + time.Second) }
	status, response = postJSON(t, server.Client(), server.URL+"/v1/presence", map[string]any{
		"hostId":    hostID,
		"requestId": requestID,
		"issuedAt":  issuedAt,
		"signature": base64.RawStdEncoding.EncodeToString(signature),
	}, "")
	if status != http.StatusUnauthorized {
		t.Fatalf("stale heartbeat replay status %d: %v", status, response)
	}
	listID := testID(t)
	listSignature := ed25519.Sign(hostPrivate, SigningMessage("list-devices", hostID, listID))
	status, response = postJSON(t, server.Client(), server.URL+"/v1/devices", map[string]string{"hostId": hostID, "requestId": listID, "signature": base64.RawStdEncoding.EncodeToString(listSignature)}, "")
	if status != http.StatusOK || response["presence"] != "offline" {
		t.Fatalf("stale presence status %d: %v", status, response)
	}
}

func TestConcurrentRedeemConsumesInvitationExactlyOnce(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	service, server := openTestService(t, filepath.Join(t.TempDir(), "directory.json"), now)
	hostPublic, hostPrivate := testKeys(t)
	hostID := registerTestHost(t, server, hostPublic, hostPrivate)
	code := testCode(t)
	createTestInvitation(t, server, hostID, hostPrivate, now, code, testID(t), now.Add(4*time.Minute))

	bodies := make([][]byte, 2)
	for i := range bodies {
		publicKey, privateKey := testKeys(t)
		requestID := testID(t)
		clientID := deviceID(publicKey)
		signature := ed25519.Sign(privateKey, SigningMessage("redeem-invitation", requestID, code, clientID))
		body, err := json.Marshal(map[string]string{
			"code":            code,
			"clientPublicKey": base64.RawStdEncoding.EncodeToString(publicKey),
			"requestId":       requestID,
			"signature":       base64.RawStdEncoding.EncodeToString(signature),
		})
		if err != nil {
			t.Fatal(err)
		}
		bodies[i] = body
	}

	statuses := make(chan int, len(bodies))
	var wait sync.WaitGroup
	for _, body := range bodies {
		wait.Add(1)
		go func(body []byte) {
			defer wait.Done()
			request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/pairings/redeem", strings.NewReader(string(body)))
			if err != nil {
				statuses <- 0
				return
			}
			response, err := server.Client().Do(request)
			if err != nil {
				statuses <- 0
				return
			}
			response.Body.Close()
			statuses <- response.StatusCode
		}(body)
	}
	wait.Wait()
	close(statuses)
	created, rejected := 0, 0
	for status := range statuses {
		if status == http.StatusCreated {
			created++
		} else if status == http.StatusNotFound {
			rejected++
		} else {
			t.Fatalf("unexpected concurrent redemption status %d", status)
		}
	}
	if created != 1 || rejected != 1 {
		t.Fatalf("one-time code outcomes: created=%d rejected=%d", created, rejected)
	}
	service.mu.Lock()
	pairingCount := len(service.data.Pairings)
	service.mu.Unlock()
	if pairingCount != 1 {
		t.Fatalf("concurrent redemption created %d pairings, want 1", pairingCount)
	}
}
