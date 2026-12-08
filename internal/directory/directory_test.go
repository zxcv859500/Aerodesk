package directory

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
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
