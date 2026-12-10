package directoryclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/zxcv859500/Aerodesk/internal/relay"
	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
)

func TestPairedSessionRequiresPerSessionApprovalAndRevokes(t *testing.T) {
	service, server := testDirectory(t)
	hostSigner, clientSigner := newTestSigner(t), newTestSigner(t)
	host := newTestClient(t, server.URL, hostSigner, WithHTTPClient(server.Client()))
	client := newTestClient(t, server.URL, clientSigner, WithHTTPClient(server.Client()))
	ctx := context.Background()
	if _, err := host.BootstrapHost(ctx, testHostKey); err != nil {
		t.Fatal(err)
	}
	invitation, err := host.CreateInvitation(ctx, time.Now().Add(4*time.Minute).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := client.RedeemInvitation(ctx, invitation.Code)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.ApprovePairing(ctx, pairing.PairID); err != nil {
		t.Fatal(err)
	}
	wrongClient := newTestClient(t, server.URL, newTestSigner(t), WithHTTPClient(server.Client()))
	if _, err := wrongClient.RequestSession(ctx, pairing.PairID); !isHTTPStatus(err, http.StatusNotFound) {
		t.Fatalf("different client key requested another device's pairing: %v", err)
	}
	wrongHost := newTestClient(t, server.URL, newTestSigner(t), WithHTTPClient(server.Client()))
	if _, err := wrongHost.PendingSessions(ctx); !isHTTPStatus(err, http.StatusUnauthorized) {
		t.Fatalf("different host key listed pending sessions: %v", err)
	}
	if _, err := client.RequestSessionForHost(ctx, pairing.PairID, strings.Repeat("0", 64), hostSigner.PublicKey()); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("request with a changed saved host ID = %v, want invalid argument", err)
	}
	if _, err := client.RequestSessionForHost(ctx, pairing.PairID, hostSigner.DeviceID(), newTestSigner(t).PublicKey()); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("request with a changed saved host key = %v, want invalid argument", err)
	}
	if pending, err := host.PendingSessions(ctx); err != nil || len(pending) != 0 {
		t.Fatalf("changed pairing identity created a host challenge: %+v, %v", pending, err)
	}
	clientPublic, err := host.SessionPublicKey(ctx)
	if err != nil || len(clientPublic) != 32 {
		t.Fatalf("session signing public key = %x, %v", clientPublic, err)
	}

	session, err := client.RequestSession(ctx, pairing.PairID)
	if err != nil || session.State != "pending" || session.Authorization != "" {
		t.Fatalf("RequestSession() = %+v, %v; want pending without authorization", session, err)
	}
	status, err := client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil || status.State != "pending" || status.Authorization != "" {
		t.Fatalf("unapproved SessionStatus() = %+v, %v", status, err)
	}
	pending, err := host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != session.SessionID {
		t.Fatalf("PendingSessions() = %+v, %v", pending, err)
	}
	if _, err := host.DecideSession(ctx, sessionauth.ApprovalChallenge{}, true); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("omitted host challenge was accepted: %v", err)
	}
	pendingAgain, err := host.PendingSessions(ctx)
	if err != nil || len(pendingAgain) != 1 || pendingAgain[0] != pending[0] {
		t.Fatalf("polling replaced a still-valid host challenge: first=%+v second=%+v error=%v", pending, pendingAgain, err)
	}
	forged := pending[0]
	forged.HostNonce = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	requestID, err := newRequestID()
	if err != nil {
		t.Fatal(err)
	}
	forgedBody, err := json.Marshal(struct {
		RequestID     string                        `json:"requestId"`
		Decision      string                        `json:"decision"`
		Challenge     sessionauth.ApprovalChallenge `json:"challenge"`
		HostSignature string                        `json:"hostSignature"`
	}{
		RequestID: requestID, Decision: "approve", Challenge: forged,
		HostSignature: base64.RawStdEncoding.EncodeToString(hostSigner.Sign(sessionauth.DecisionMessage(forged, "approve"))),
	})
	if err != nil {
		t.Fatal(err)
	}
	forgedResponse, err := server.Client().Post(server.URL+"/v1/sessions/decision", "application/json", bytes.NewReader(forgedBody))
	if err != nil {
		t.Fatal(err)
	}
	_ = forgedResponse.Body.Close()
	if forgedResponse.StatusCode != http.StatusConflict {
		t.Fatalf("server accepted host-signed forged challenge: HTTP %d", forgedResponse.StatusCode)
	}
	wrongHostRequestID, err := newRequestID()
	if err != nil {
		t.Fatal(err)
	}
	wrongHostBody, err := json.Marshal(struct {
		RequestID     string                        `json:"requestId"`
		Decision      string                        `json:"decision"`
		Challenge     sessionauth.ApprovalChallenge `json:"challenge"`
		HostSignature string                        `json:"hostSignature"`
	}{
		RequestID: wrongHostRequestID, Decision: "approve", Challenge: pending[0],
		HostSignature: base64.RawStdEncoding.EncodeToString(newTestSigner(t).Sign(sessionauth.DecisionMessage(pending[0], "approve"))),
	})
	if err != nil {
		t.Fatal(err)
	}
	wrongHostResponse, err := server.Client().Post(server.URL+"/v1/sessions/decision", "application/json", bytes.NewReader(wrongHostBody))
	if err != nil {
		t.Fatal(err)
	}
	_ = wrongHostResponse.Body.Close()
	if wrongHostResponse.StatusCode != http.StatusUnauthorized {
		t.Fatalf("server accepted a decision signed by another host key: HTTP %d", wrongHostResponse.StatusCode)
	}
	altered := pending[0]
	altered.HostNonce = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := host.DecideSession(ctx, altered, true); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("altered server challenge was accepted: %v", err)
	}
	denied, err := host.DecideSession(ctx, pending[0], false)
	if err != nil || denied.State != "denied" || denied.Authorization != "" {
		t.Fatalf("host denial = %+v, %v", denied, err)
	}
	deniedRetry, err := host.DecideSession(ctx, pending[0], false)
	if err != nil || deniedRetry.State != "denied" || deniedRetry.Authorization != "" {
		t.Fatalf("retry after lost denial response = %+v, %v", deniedRetry, err)
	}
	deniedStatus, err := client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil || deniedStatus.State != "denied" || deniedStatus.Authorization != "" {
		t.Fatalf("denied session status = %+v, %v", deniedStatus, err)
	}

	session, err = client.RequestSession(ctx, pairing.PairID)
	if err != nil {
		t.Fatalf("request after denial: %v", err)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != session.SessionID {
		t.Fatalf("pending session for cancellation = %+v, %v", pending, err)
	}
	if err := client.EndSession(ctx, session.SessionID, pairing.PairID, "viewer"); err != nil {
		t.Fatalf("cancel pending session: %v", err)
	}
	cancelled, err := client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil || cancelled.State != "ended" || cancelled.Authorization != "" {
		t.Fatalf("cancelled session status = %+v, %v", cancelled, err)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("cancelled session remained pending: %+v, %v", pending, err)
	}

	session, err = client.RequestSession(ctx, pairing.PairID)
	if err != nil {
		t.Fatalf("request after cancellation: %v", err)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != session.SessionID {
		t.Fatalf("pending session for approval = %+v, %v", pending, err)
	}

	approved, err := host.DecideSession(ctx, pending[0], true)
	if err != nil || approved.State != "approved" || approved.Authorization == "" {
		t.Fatalf("host approval = %+v, %v", approved, err)
	}
	hostClaims, err := sessionauth.Verify(clientPublic, approved.Authorization, "host", time.Now())
	if err != nil || hostClaims.SessionID != session.SessionID || hostClaims.PairID != pairing.PairID {
		t.Fatalf("host authorization claims = %+v, %v", hostClaims, err)
	}
	clientStatus, err := client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil || clientStatus.State != "approved" || clientStatus.Authorization == "" {
		t.Fatalf("approved client status = %+v, %v", clientStatus, err)
	}
	clientClaims, err := sessionauth.Verify(clientPublic, clientStatus.Authorization, "viewer", time.Now())
	if err != nil || clientClaims.SessionID != session.SessionID || clientClaims.HostNonce != hostClaims.HostNonce {
		t.Fatalf("client authorization claims = %+v, %v", clientClaims, err)
	}
	if service.SessionActive(session.SessionID) != true {
		t.Fatal("approved session is not active")
	}
	approvalRetry, err := host.DecideSession(ctx, pending[0], true)
	if err != nil || approvalRetry.Authorization != approved.Authorization || approvalRetry.ExpiresAt != approved.ExpiresAt {
		t.Fatalf("retry after lost approval response = %+v, %v", approvalRetry, err)
	}
	if _, err := host.DecideSession(ctx, pending[0], false); err == nil {
		t.Fatal("conflicting host decision after approval was accepted")
	}
	if _, err := client.RequestSession(ctx, pairing.PairID); !isHTTPStatus(err, http.StatusConflict) {
		t.Fatalf("second active session request = %v, want busy conflict", err)
	}
	if err := client.EndSession(ctx, session.SessionID, pairing.PairID, "viewer"); err != nil {
		t.Fatalf("end session: %v", err)
	}
	if service.SessionActive(session.SessionID) {
		t.Fatal("ended session is still active")
	}
	ended, err := client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil || ended.State != "ended" || ended.Authorization != "" {
		t.Fatalf("ended SessionStatus() = %+v, %v", ended, err)
	}

	second, err := client.RequestSession(ctx, pairing.PairID)
	if err != nil {
		t.Fatalf("second session after end: %v", err)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != second.SessionID {
		t.Fatalf("second PendingSessions() = %+v, %v", pending, err)
	}
	if _, err := host.DecideSession(ctx, pending[0], true); err != nil {
		t.Fatalf("approve second session: %v", err)
	}
	var invalidated string
	service.SetSessionInvalidator(func(id string) { invalidated = id })
	if err := host.RevokePairing(ctx, pairing.PairID); err != nil {
		t.Fatalf("revoke pair: %v", err)
	}
	if invalidated != second.SessionID || service.SessionActive(second.SessionID) {
		t.Fatalf("pair revoke invalidated %q, session active=%t", invalidated, service.SessionActive(second.SessionID))
	}
	revoked, err := client.SessionStatus(ctx, second.SessionID, pairing.PairID)
	if err != nil || revoked.State != "revoked" || revoked.Authorization != "" {
		t.Fatalf("revoked SessionStatus() = %+v, %v", revoked, err)
	}
}

func TestRequestSessionReturnsChallengeIDWhenFinalResponseIsLost(t *testing.T) {
	_, server := testDirectory(t)
	defer server.Close()
	ctx := context.Background()
	hostSigner, clientSigner := newTestSigner(t), newTestSigner(t)
	host := newTestClient(t, server.URL, hostSigner, WithHTTPClient(server.Client()))
	if _, err := host.BootstrapHost(ctx, testHostKey); err != nil {
		t.Fatal(err)
	}
	invitation, err := host.CreateInvitation(ctx, time.Now().Add(4*time.Minute).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	client := newTestClient(t, server.URL, clientSigner, WithHTTPClient(server.Client()))
	pairing, err := client.RedeemInvitation(ctx, invitation.Code)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.ApprovePairing(ctx, pairing.PairID); err != nil {
		t.Fatal(err)
	}

	transport := &dropSessionRequestResponse{next: server.Client().Transport}
	uncertainClient := newTestClient(t, server.URL, clientSigner, WithHTTPClient(&http.Client{Transport: transport}))
	session, err := uncertainClient.RequestSession(ctx, pairing.PairID)
	var unknown *SessionRequestOutcomeUnknownError
	if !errors.As(err, &unknown) {
		t.Fatalf("RequestSession() error = %v, want unknown outcome", err)
	}
	if session.SessionID == "" || session.SessionID != unknown.Session.SessionID || session.State != "unknown" || session.Authorization != "" {
		t.Fatalf("uncertain session = %+v, typed error = %+v", session, unknown.Session)
	}
	status, err := uncertainClient.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil || status.State != "pending" {
		t.Fatalf("status after lost response = %+v, %v", status, err)
	}
	pending, err := host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != session.SessionID {
		t.Fatalf("host pending sessions = %+v, %v", pending, err)
	}
}

type dropSessionRequestResponse struct {
	next http.RoundTripper
}

func (transport *dropSessionRequestResponse) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.next.RoundTrip(request)
	if err != nil || !strings.HasSuffix(request.URL.Path, "/v1/sessions/request") {
		return response, err
	}
	_ = response.Body.Close()
	return nil, errors.New("simulated lost session request response")
}

func TestSessionEndAndPairRevocationImmediatelyCloseActiveRelaySessions(t *testing.T) {
	service := openTestDirectory(t)
	relayServer, err := relay.New(relay.Config{
		HostKey: testHostKey, SessionPublicKey: service.SessionPublicKey(), SessionActive: service.SessionActive,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = relayServer.Close() })
	service.SetSessionInvalidator(relayServer.CloseSession)
	mux := http.NewServeMux()
	mux.Handle("/v1/", service.Handler())
	mux.Handle("/ws", relayServer.Handler())
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	hostSigner, clientSigner := newTestSigner(t), newTestSigner(t)
	host := newTestClient(t, server.URL, hostSigner, WithHTTPClient(server.Client()))
	client := newTestClient(t, server.URL, clientSigner, WithHTTPClient(server.Client()))
	ctx := context.Background()
	if _, err := host.BootstrapHost(ctx, testHostKey); err != nil {
		t.Fatal(err)
	}
	invite, err := host.CreateInvitation(ctx, time.Now().Add(4*time.Minute).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := client.RedeemInvitation(ctx, invite.Code)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.ApprovePairing(ctx, pairing.PairID); err != nil {
		t.Fatal(err)
	}
	session, err := client.RequestSession(ctx, pairing.PairID)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending session = %+v, %v", pending, err)
	}
	hostGrant, err := host.DecideSession(ctx, pending[0], true)
	if err != nil {
		t.Fatal(err)
	}
	viewerGrant, err := client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil {
		t.Fatal(err)
	}

	dial := func(sessionID, role, authorization string) *websocket.Conn {
		t.Helper()
		url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
		connection, _, dialErr := websocket.DefaultDialer.Dial(url, nil)
		if dialErr != nil {
			t.Fatal(dialErr)
		}
		if writeErr := connection.WriteJSON(map[string]string{
			"type": "session", "role": role, "room": sessionID, "authorization": authorization,
		}); writeErr != nil {
			t.Fatal(writeErr)
		}
		return connection
	}
	readType := func(connection *websocket.Conn) string {
		t.Helper()
		_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
		var response struct {
			Type string `json:"type"`
		}
		if err := connection.ReadJSON(&response); err != nil {
			t.Fatal(err)
		}
		return response.Type
	}
	hostSocket := dial(session.SessionID, "host", hostGrant.Authorization)
	defer hostSocket.Close()
	if got := readType(hostSocket); got != "ready" {
		t.Fatalf("host relay response = %q, want ready", got)
	}
	viewerSocket := dial(session.SessionID, "viewer", viewerGrant.Authorization)
	defer viewerSocket.Close()
	if got := readType(viewerSocket); got != "ready" {
		t.Fatalf("viewer relay response = %q, want ready", got)
	}
	if got := readType(hostSocket); got != "peer-joined" {
		t.Fatalf("host join response = %q, want peer-joined", got)
	}
	if got := readType(viewerSocket); got != "peer-joined" {
		t.Fatalf("viewer join response = %q, want peer-joined", got)
	}
	if err := client.EndSession(ctx, session.SessionID, pairing.PairID, "viewer"); err != nil {
		t.Fatalf("end active relay session: %v", err)
	}
	for name, connection := range map[string]*websocket.Conn{"host": hostSocket, "viewer": viewerSocket} {
		_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err := connection.ReadMessage(); err == nil {
			t.Fatalf("session end left the %s relay peer connected", name)
		}
	}
	if service.SessionActive(session.SessionID) {
		t.Fatal("ended API session still authorizes a relay peer")
	}

	session, err = client.RequestSession(ctx, pairing.PairID)
	if err != nil {
		t.Fatalf("request session after ending the prior session: %v", err)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != session.SessionID {
		t.Fatalf("pending session after end = %+v, %v", pending, err)
	}
	hostGrant, err = host.DecideSession(ctx, pending[0], true)
	if err != nil {
		t.Fatal(err)
	}
	viewerGrant, err = client.SessionStatus(ctx, session.SessionID, pairing.PairID)
	if err != nil {
		t.Fatal(err)
	}
	hostSocket = dial(session.SessionID, "host", hostGrant.Authorization)
	defer hostSocket.Close()
	if got := readType(hostSocket); got != "ready" {
		t.Fatalf("second host relay response = %q, want ready", got)
	}
	viewerSocket = dial(session.SessionID, "viewer", viewerGrant.Authorization)
	defer viewerSocket.Close()
	if got := readType(viewerSocket); got != "ready" {
		t.Fatalf("second viewer relay response = %q, want ready", got)
	}
	if got := readType(hostSocket); got != "peer-joined" {
		t.Fatalf("second host join response = %q, want peer-joined", got)
	}
	if got := readType(viewerSocket); got != "peer-joined" {
		t.Fatalf("second viewer join response = %q, want peer-joined", got)
	}

	if err := host.RevokePairing(ctx, pairing.PairID); err != nil {
		t.Fatal(err)
	}
	for name, connection := range map[string]*websocket.Conn{"host": hostSocket, "viewer": viewerSocket} {
		_ = connection.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err := connection.ReadMessage(); err == nil {
			t.Fatalf("pair revocation left the %s relay peer connected", name)
		}
	}
	if service.SessionActive(session.SessionID) {
		t.Fatal("revoked pairing still authorizes the active relay session")
	}

	late := dial(session.SessionID, "viewer", viewerGrant.Authorization)
	defer late.Close()
	_ = late.SetReadDeadline(time.Now().Add(2 * time.Second))
	var rejection struct {
		Type       string            `json:"type"`
		ICEServers []json.RawMessage `json:"iceServers"`
	}
	if err := late.ReadJSON(&rejection); err != nil {
		t.Fatal(err)
	}
	if rejection.Type != "error" || len(rejection.ICEServers) != 0 {
		t.Fatalf("revoked grant was not rejected without ICE details: %+v", rejection)
	}
}

func isHTTPStatus(err error, status int) bool {
	var httpError *HTTPError
	return errors.As(err, &httpError) && httpError.StatusCode == status
}
