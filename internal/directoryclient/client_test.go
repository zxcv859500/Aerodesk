package directoryclient

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/directory"
)

const testHostKey = "test-only-bootstrap-secret-with-more-than-32-bytes"

type testSigner struct {
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
	deviceID   string
	badSign    bool
}

func newTestSigner(t *testing.T) *testSigner {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(publicKey)
	return &testSigner{privateKey: privateKey, publicKey: publicKey, deviceID: hex.EncodeToString(hash[:])}
}

func (s *testSigner) PublicKey() []byte { return append([]byte(nil), s.publicKey...) }
func (s *testSigner) DeviceID() string  { return s.deviceID }
func (s *testSigner) Sign(message []byte) []byte {
	if s.badSign {
		return make([]byte, ed25519.SignatureSize)
	}
	return ed25519.Sign(s.privateKey, message)
}

func openTestDirectory(t *testing.T) *directory.Service {
	t.Helper()
	service, err := directory.Open(t.TempDir()+"/directory.json", testHostKey)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func testDirectory(t *testing.T) (*directory.Service, *httptest.Server) {
	t.Helper()
	service := openTestDirectory(t)
	server := httptest.NewServer(service.Handler())
	t.Cleanup(server.Close)
	return service, server
}

func newTestClient(t *testing.T, endpoint string, signer Signer, options ...Option) *Client {
	t.Helper()
	client, err := New(endpoint, signer, options...)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestClientSignedDirectoryLifecycle(t *testing.T) {
	_, server := testDirectory(t)
	hostSigner, clientSigner := newTestSigner(t), newTestSigner(t)
	host := newTestClient(t, server.URL, hostSigner, WithHTTPClient(server.Client()))
	client := newTestClient(t, server.URL, clientSigner, WithHTTPClient(server.Client()))
	ctx := context.Background()

	hostID, err := host.BootstrapHost(ctx, testHostKey)
	if err != nil || hostID != hostSigner.deviceID {
		t.Fatalf("bootstrap host = %q, %v", hostID, err)
	}

	expiresAt := time.Now().UTC().Add(4 * time.Minute).Truncate(time.Second)
	invitation, err := host.CreateInvitation(ctx, expiresAt)
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if invitation.State != "waiting" || len(invitation.Code) != 32 || invitation.ExpiresAt.Unix() != expiresAt.Unix() {
		t.Fatalf("unexpected invitation: %+v", invitation)
	}

	pairing, err := client.RedeemInvitation(ctx, invitation.Code)
	if err != nil {
		t.Fatalf("redeem invitation: %v", err)
	}
	if pairing.State != "pending" || pairing.HostID != hostID || pairing.ClientID != clientSigner.deviceID ||
		!bytes.Equal(pairing.HostPublicKey, hostSigner.publicKey) {
		t.Fatalf("unexpected pairing: %+v", pairing)
	}
	retriedClient := newTestClient(t, server.URL, clientSigner, WithHTTPClient(server.Client()))
	recovered, err := retriedClient.RedeemInvitation(ctx, invitation.Code)
	if err != nil || recovered.PairID != pairing.PairID {
		t.Fatalf("retry redeem = %+v, %v; want pair %q", recovered, err, pairing.PairID)
	}
	retriedClient.now = func() time.Time { return time.Now().Add(6 * time.Minute) }
	delayedRecovery, err := retriedClient.RedeemInvitation(ctx, invitation.Code)
	if err != nil || delayedRecovery.PairID != pairing.PairID {
		t.Fatalf("expired-code recovery = %+v, %v; want pair %q", delayedRecovery, err, pairing.PairID)
	}

	status, err := client.PairingStatus(ctx, pairing.PairID)
	if err != nil || status.State != "pending" || status.Presence != "offline" {
		t.Fatalf("pending status = %+v, %v", status, err)
	}

	devices, err := host.ListDevices(ctx)
	if err != nil || len(devices.Devices) != 1 || devices.Devices[0].State != "pending" ||
		devices.Devices[0].ClientID != clientSigner.deviceID {
		t.Fatalf("pending devices = %+v, %v", devices, err)
	}

	presence, err := host.Heartbeat(ctx)
	if err != nil || presence.Presence != "online" {
		t.Fatalf("heartbeat = %+v, %v", presence, err)
	}
	status, err = client.PairingStatus(ctx, pairing.PairID)
	if err != nil || status.Presence != "online" {
		t.Fatalf("online status = %+v, %v", status, err)
	}

	if err := host.ApprovePairing(ctx, pairing.PairID); err != nil {
		t.Fatalf("approve pairing: %v", err)
	}
	status, err = client.PairingStatus(ctx, pairing.PairID)
	if err != nil || status.State != "approved" {
		t.Fatalf("approved status = %+v, %v", status, err)
	}

	if err := host.RevokePairing(ctx, pairing.PairID); err != nil {
		t.Fatalf("revoke pairing: %v", err)
	}
	status, err = client.PairingStatus(ctx, pairing.PairID)
	if err != nil || status.State != "revoked" {
		t.Fatalf("revoked status = %+v, %v", status, err)
	}
	devices, err = host.ListDevices(ctx)
	if err != nil || len(devices.Devices) != 1 || devices.Devices[0].State != "revoked" {
		t.Fatalf("revoked devices = %+v, %v", devices, err)
	}
}

func TestClientRejectsInvalidSignatureAndExpiredInvitation(t *testing.T) {
	_, server := testDirectory(t)
	signer := newTestSigner(t)
	client := newTestClient(t, server.URL, signer, WithHTTPClient(server.Client()))
	ctx := context.Background()

	signer.badSign = true
	_, err := client.BootstrapHost(ctx, testHostKey)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("invalid signature error = %v, want HTTP 401", err)
	}
	signer.badSign = false
	if _, err := client.BootstrapHost(ctx, testHostKey); err != nil {
		t.Fatalf("bootstrap host: %v", err)
	}

	client.now = func() time.Time { return time.Now().UTC().Add(-10 * time.Minute) }
	_, err = client.CreateInvitation(ctx, client.now().Add(3*time.Minute))
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("expired invitation error = %v, want HTTP 400", err)
	}
}

func TestClientDoesNotReplayDuplicateSignedRequest(t *testing.T) {
	service := openTestDirectory(t)
	var capturedPath string
	var capturedBody []byte
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read captured request: %v", err)
		}
		if r.URL.Path == "/v1/pairings" {
			capturedPath = r.URL.Path
			capturedBody = append([]byte(nil), body...)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		service.Handler().ServeHTTP(w, r)
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	signer := newTestSigner(t)
	client := newTestClient(t, server.URL, signer, WithHTTPClient(server.Client()))
	if _, err := client.BootstrapHost(context.Background(), testHostKey); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CreateInvitation(context.Background(), time.Now().Add(4*time.Minute).Truncate(time.Second)); err != nil {
		t.Fatalf("create invitation: %v", err)
	}
	if capturedPath != "/v1/pairings" || len(capturedBody) == 0 {
		t.Fatal("signed invitation request was not captured")
	}

	replay, err := http.NewRequest(http.MethodPost, server.URL+capturedPath, bytes.NewReader(capturedBody))
	if err != nil {
		t.Fatal(err)
	}
	replay.Header.Set("Content-Type", "application/json")
	response, err := server.Client().Do(replay)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusConflict {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("replayed signed request status %d: %s", response.StatusCode, body)
	}
}

func TestRedeemInvitationRejectsTamperedHostTranscript(t *testing.T) {
	service := openTestDirectory(t)
	hostSigner, clientSigner := newTestSigner(t), newTestSigner(t)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/pairings/redeem" {
			service.Handler().ServeHTTP(w, r)
			return
		}
		recorder := httptest.NewRecorder()
		service.Handler().ServeHTTP(recorder, r)
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Errorf("decode redeem response: %v", err)
		}
		body["hostInvitationSignature"] = strings.Repeat("A", 86)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(recorder.Code)
		_ = json.NewEncoder(w).Encode(body)
	})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := newTestClient(t, server.URL, clientSigner, WithHTTPClient(server.Client()))
	hostClient := newTestClient(t, server.URL, hostSigner, WithHTTPClient(server.Client()))
	if _, err := hostClient.BootstrapHost(context.Background(), testHostKey); err != nil {
		t.Fatal(err)
	}
	invitation, err := hostClient.CreateInvitation(context.Background(), time.Now().Add(4*time.Minute).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.RedeemInvitation(context.Background(), invitation.Code); !errors.Is(err, ErrInvalidResponse) {
		t.Fatalf("tampered host transcript error = %v, want ErrInvalidResponse", err)
	}
}

func TestEndpointValidationAndHTTPErrorDoesNotExposeBody(t *testing.T) {
	signer := newTestSigner(t)
	if _, err := New("http://directory.example/api/directory", signer); !errors.Is(err, ErrInvalidEndpoint) {
		t.Fatalf("non-loopback HTTP endpoint error = %v", err)
	}
	if _, err := New("https://directory.example/api/directory", signer); err != nil {
		t.Fatalf("HTTPS endpoint rejected: %v", err)
	}
	if _, err := New("http://127.0.0.1:8080/api/directory", signer); err != nil {
		t.Fatalf("loopback HTTP endpoint rejected: %v", err)
	}

	const marker = "response-body-must-not-escape"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, marker)
	}))
	defer server.Close()
	client := newTestClient(t, server.URL, signer, WithHTTPClient(server.Client()))
	_, err := client.BootstrapHost(context.Background(), testHostKey)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized || strings.Contains(err.Error(), marker) {
		t.Fatalf("HTTP error leaked body or lost status: %v", err)
	}
}

func TestClientUsesHTTPSDirectoryMountAndBootstrapBearerOnce(t *testing.T) {
	service := openTestDirectory(t)
	var authorizationByPath = map[string]string{}
	mounted := http.StripPrefix("/api/directory", service.Handler())
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorizationByPath[r.URL.Path] = r.Header.Get("Authorization")
		mounted.ServeHTTP(w, r)
	}))
	defer server.Close()

	signer := newTestSigner(t)
	client := newTestClient(t, server.URL+"/api/directory", signer, WithHTTPClient(server.Client()))
	if _, err := client.BootstrapHost(context.Background(), testHostKey); err != nil {
		t.Fatalf("HTTPS bootstrap: %v", err)
	}
	if _, err := client.Heartbeat(context.Background()); err != nil {
		t.Fatalf("HTTPS heartbeat: %v", err)
	}
	if authorizationByPath["/api/directory/v1/hosts/bootstrap"] != "Bearer "+testHostKey {
		t.Fatal("bootstrap bearer was not sent only to the bootstrap endpoint")
	}
	if authorizationByPath["/api/directory/v1/presence"] != "" {
		t.Fatal("bootstrap bearer was sent to a non-bootstrap endpoint")
	}
}

func TestClientDoesNotFollowRedirects(t *testing.T) {
	targetCalls := 0
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { targetCalls++ }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	client := newTestClient(t, source.URL, newTestSigner(t), WithHTTPClient(source.Client()))
	_, err := client.BootstrapHost(context.Background(), testHostKey)
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusTemporaryRedirect || targetCalls != 0 {
		t.Fatalf("redirect handling error=%v target calls=%d", err, targetCalls)
	}
}

func TestNewRejectsMismatchedSignerDeviceID(t *testing.T) {
	signer := newTestSigner(t)
	signer.deviceID = strings.Repeat("0", 64)
	if _, err := New("https://directory.example", signer); !errors.Is(err, ErrInvalidIdentity) {
		t.Fatalf("mismatched identity error = %v", err)
	}
}
