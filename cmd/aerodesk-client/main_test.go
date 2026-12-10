package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/devicelist"
	"github.com/zxcv859500/Aerodesk/internal/directory"
	"github.com/zxcv859500/Aerodesk/internal/directoryclient"
)

const cliTestHostKey = "cli-test-bootstrap-key-long-enough-for-directory"

type cliSigner struct {
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
	deviceID   string
}

func newCLISigner(t *testing.T) *cliSigner {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(publicKey)
	return &cliSigner{privateKey: privateKey, publicKey: publicKey, deviceID: hex.EncodeToString(digest[:])}
}

func (s *cliSigner) PublicKey() []byte          { return append([]byte(nil), s.publicKey...) }
func (s *cliSigner) DeviceID() string           { return s.deviceID }
func (s *cliSigner) Sign(message []byte) []byte { return ed25519.Sign(s.privateKey, message) }

func TestPairingCommandsCompleteLocalManagementFlow(t *testing.T) {
	service, err := directory.Open(filepath.Join(t.TempDir(), "directory.json"), cliTestHostKey)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(service.Handler())
	defer server.Close()
	hostSigner, clientSigner := newCLISigner(t), newCLISigner(t)
	build := func(signer directoryclient.Signer) clientBuilder {
		return func(endpoint string, _ directoryclient.Signer) (*directoryclient.Client, error) {
			return directoryclient.New(endpoint, signer, directoryclient.WithHTTPClient(server.Client()))
		}
	}
	hostClient, err := build(hostSigner)(server.URL, hostSigner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hostClient.BootstrapHost(context.Background(), cliTestHostKey); err != nil {
		t.Fatal(err)
	}
	if _, err := hostClient.Heartbeat(context.Background()); err != nil {
		t.Fatal(err)
	}
	invitation, err := hostClient.CreateInvitation(context.Background(), time.Now().Add(4*time.Minute).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}

	listPath := filepath.Join(t.TempDir(), "devices.json")
	list, err := devicelist.Open(listPath)
	if err != nil {
		t.Fatal(err)
	}
	clientBuilderForTest := build(clientSigner)
	if err := runWith(
		context.Background(), []string{"pair", "--directory", server.URL, "--name", strings.Repeat("x", 129)},
		strings.NewReader(invitation.Code+"\n"), &bytes.Buffer{}, list,
		func() (directoryclient.Signer, error) { return clientSigner, nil }, clientBuilderForTest,
	); err == nil {
		t.Fatal("oversized display name should fail before redeeming the invitation")
	}
	var pairOutput bytes.Buffer
	err = runWith(
		context.Background(), []string{"pair", "--directory", server.URL, "--name", "Lab Mac"},
		strings.NewReader(invitation.Code+"\n"), &pairOutput, list,
		func() (directoryclient.Signer, error) { return clientSigner, nil }, clientBuilderForTest,
	)
	if err != nil {
		t.Fatalf("pair command: %v", err)
	}
	if !strings.Contains(pairOutput.String(), "Lab Mac") ||
		!strings.Contains(pairOutput.String(), "aerodesk-client devices") ||
		strings.Contains(pairOutput.String(), cliTestHostKey) {
		t.Fatalf("unexpected pair output: %q", pairOutput.String())
	}
	devices, err := list.List()
	if err != nil || len(devices) != 1 || devices[0].DisplayName != "Lab Mac" || devices[0].HostID != hostSigner.deviceID {
		t.Fatalf("saved devices = %+v, %v", devices, err)
	}
	stored, err := os.ReadFile(listPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(stored, []byte(invitation.Code)) || bytes.Contains(stored, []byte(cliTestHostKey)) {
		t.Fatal("local device list persisted a one-time code or bootstrap key")
	}

	pairID := devices[0].PairID
	var approveOutput bytes.Buffer
	if err := runWith(
		context.Background(), []string{"host", "approve", "--directory", server.URL, "--pair-id", pairID},
		strings.NewReader(""), &approveOutput, list,
		func() (directoryclient.Signer, error) { return hostSigner, nil }, build(hostSigner),
	); err != nil {
		t.Fatalf("approve command: %v", err)
	}
	var devicesOutput bytes.Buffer
	if err := runWith(
		context.Background(), []string{"devices"}, strings.NewReader(""), &devicesOutput, list,
		func() (directoryclient.Signer, error) { return clientSigner, nil }, clientBuilderForTest,
	); err != nil {
		t.Fatalf("devices command: %v", err)
	}
	if !strings.Contains(devicesOutput.String(), "approved") || !strings.Contains(devicesOutput.String(), "online") {
		t.Fatalf("unexpected device status output: %q", devicesOutput.String())
	}
	var hostDevicesOutput bytes.Buffer
	if err := runWith(
		context.Background(), []string{"host", "devices", "--directory", server.URL}, strings.NewReader(""), &hostDevicesOutput, list,
		func() (directoryclient.Signer, error) { return hostSigner, nil }, build(hostSigner),
	); err != nil {
		t.Fatalf("host devices command: %v", err)
	}
	if !strings.Contains(hostDevicesOutput.String(), pairID) ||
		!strings.Contains(hostDevicesOutput.String(), "approved") ||
		!strings.Contains(hostDevicesOutput.String(), "Host presence: online") {
		t.Fatalf("unexpected host device output: %q", hostDevicesOutput.String())
	}
	if err := runWith(
		context.Background(), []string{"host", "revoke", "--directory", server.URL, "--pair-id", pairID}, strings.NewReader(""), &approveOutput, list,
		func() (directoryclient.Signer, error) { return hostSigner, nil }, build(hostSigner),
	); err != nil {
		t.Fatalf("revoke command: %v", err)
	}
	client, err := clientBuilderForTest(server.URL, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	status, err := client.PairingStatus(context.Background(), pairID)
	if err != nil || status.State != "revoked" {
		t.Fatalf("revoked status after host command = %+v, %v", status, err)
	}

	var forgetOutput bytes.Buffer
	if err := runWith(
		context.Background(), []string{"forget", "--pair-id", pairID}, strings.NewReader(""), &forgetOutput, list,
		func() (directoryclient.Signer, error) { return clientSigner, nil }, clientBuilderForTest,
	); err != nil {
		t.Fatalf("forget command: %v", err)
	}
	devices, err = list.List()
	if err != nil || len(devices) != 0 {
		t.Fatalf("forgotten list = %+v, %v", devices, err)
	}
}

func TestHostInviteReadsBootstrapKeyFromEnvironment(t *testing.T) {
	service, err := directory.Open(filepath.Join(t.TempDir(), "directory.json"), cliTestHostKey)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(service.Handler())
	defer server.Close()
	signer := newCLISigner(t)
	t.Setenv("AERODESK_HOST_KEY", cliTestHostKey)
	devices, err := devicelist.Open(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	build := func(endpoint string, _ directoryclient.Signer) (*directoryclient.Client, error) {
		return directoryclient.New(endpoint, signer, directoryclient.WithHTTPClient(server.Client()))
	}
	var output bytes.Buffer
	err = runWith(
		context.Background(), []string{"host", "invite", "--directory", server.URL}, strings.NewReader(""), &output, devices,
		func() (directoryclient.Signer, error) { return signer, nil }, build,
	)
	if err != nil {
		t.Fatalf("host invite command: %v", err)
	}
	if !strings.Contains(output.String(), "Pairing code:") || strings.Contains(output.String(), cliTestHostKey) {
		t.Fatalf("unexpected invite output: %q", output.String())
	}
}

func TestPairedSessionJSONCommandsRequestApproveStatusAndCancel(t *testing.T) {
	service, err := directory.Open(filepath.Join(t.TempDir(), "directory.json"), cliTestHostKey)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(service.Handler())
	defer server.Close()
	hostSigner, clientSigner := newCLISigner(t), newCLISigner(t)
	build := func(signer directoryclient.Signer) clientBuilder {
		return func(endpoint string, _ directoryclient.Signer) (*directoryclient.Client, error) {
			return directoryclient.New(endpoint, signer, directoryclient.WithHTTPClient(server.Client()))
		}
	}
	host, err := build(hostSigner)(server.URL, hostSigner)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := host.BootstrapHost(ctx, cliTestHostKey); err != nil {
		t.Fatal(err)
	}
	if _, err := host.Heartbeat(ctx); err != nil {
		t.Fatal(err)
	}
	invitation, err := host.CreateInvitation(ctx, time.Now().Add(4*time.Minute).Truncate(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	clientBuild := build(clientSigner)
	client, err := clientBuild(server.URL, clientSigner)
	if err != nil {
		t.Fatal(err)
	}
	pairing, err := client.RedeemInvitation(ctx, invitation.Code)
	if err != nil {
		t.Fatal(err)
	}
	devicePath := filepath.Join(t.TempDir(), "devices.json")
	store, err := devicelist.Open(devicePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Upsert(devicelist.Device{
		PairID: pairing.PairID, HostID: pairing.HostID, HostPublicKey: pairing.HostPublicKey,
		DirectoryURL: server.URL, DisplayName: "Lab PC", AddedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := host.ApprovePairing(ctx, pairing.PairID); err != nil {
		t.Fatal(err)
	}
	loadClientIdentity := func() (directoryclient.Signer, error) { return clientSigner, nil }

	var devicesOutput bytes.Buffer
	if err := runWith(ctx, []string{"devices", "--json"}, strings.NewReader(""), &devicesOutput, store, loadClientIdentity, clientBuild); err != nil {
		t.Fatalf("devices --json: %v", err)
	}
	var deviceList struct {
		Devices []deviceStatusJSON `json:"devices"`
	}
	if err := json.Unmarshal(devicesOutput.Bytes(), &deviceList); err != nil {
		t.Fatalf("decode devices JSON %q: %v", devicesOutput.String(), err)
	}
	if len(deviceList.Devices) != 1 || deviceList.Devices[0].PairID != pairing.PairID ||
		deviceList.Devices[0].DirectoryURL != server.URL ||
		deviceList.Devices[0].State != "approved" || deviceList.Devices[0].Presence != "online" ||
		!deviceList.Devices[0].StatusAvailable || deviceList.Devices[0].IdentityChanged {
		t.Fatalf("unexpected devices JSON: %+v", deviceList)
	}

	var requestOutput bytes.Buffer
	if err := runWith(ctx, []string{"session", "request", "--pair-id", pairing.PairID}, strings.NewReader(""), &requestOutput, store, loadClientIdentity, clientBuild); err != nil {
		t.Fatalf("session request: %v", err)
	}
	var requested sessionJSON
	if err := json.Unmarshal(requestOutput.Bytes(), &requested); err != nil {
		t.Fatalf("decode request JSON %q: %v", requestOutput.String(), err)
	}
	if requested.SessionID == "" || requested.PairID != pairing.PairID || requested.State != "pending" ||
		requested.Authorization != "" || requested.OutcomeUnknown {
		t.Fatalf("unexpected request result: %+v", requested)
	}
	pending, err := host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != requested.SessionID {
		t.Fatalf("host pending sessions = %+v, %v", pending, err)
	}
	if _, err := host.DecideSession(ctx, pending[0], true); err != nil {
		t.Fatalf("host approval: %v", err)
	}

	var statusOutput bytes.Buffer
	if err := runWith(ctx, []string{"session", "status", "--pair-id", pairing.PairID, "--session-id", requested.SessionID}, strings.NewReader(""), &statusOutput, store, loadClientIdentity, clientBuild); err != nil {
		t.Fatalf("approved session status: %v", err)
	}
	var approved sessionJSON
	if err := json.Unmarshal(statusOutput.Bytes(), &approved); err != nil {
		t.Fatalf("decode approved status JSON %q: %v", statusOutput.String(), err)
	}
	if approved.State != "approved" || approved.Authorization == "" || approved.HostID != pairing.HostID {
		t.Fatalf("unexpected approved status: %+v", approved)
	}
	storedDevices, err := os.ReadFile(devicePath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(storedDevices, []byte(approved.Authorization)) {
		t.Fatal("session authorization was persisted with paired device metadata")
	}

	var cancelOutput bytes.Buffer
	if err := runWith(ctx, []string{"session", "cancel", "--pair-id", pairing.PairID, "--session-id", requested.SessionID}, strings.NewReader(""), &cancelOutput, store, loadClientIdentity, clientBuild); err != nil {
		t.Fatalf("session cancel: %v", err)
	}
	var cancelled sessionJSON
	if err := json.Unmarshal(cancelOutput.Bytes(), &cancelled); err != nil {
		t.Fatalf("decode cancel JSON %q: %v", cancelOutput.String(), err)
	}
	if cancelled.SessionID != requested.SessionID || cancelled.State != "ended" || cancelled.Authorization != "" {
		t.Fatalf("unexpected cancel result: %+v", cancelled)
	}

	uncertainBuilder := func(endpoint string, signer directoryclient.Signer) (*directoryclient.Client, error) {
		return directoryclient.New(endpoint, signer, directoryclient.WithHTTPClient(&http.Client{
			Transport: &dropFinalSessionResponse{next: server.Client().Transport},
		}))
	}
	var uncertainOutput bytes.Buffer
	if err := runWith(ctx, []string{"session", "request", "--pair-id", pairing.PairID}, strings.NewReader(""), &uncertainOutput, store, loadClientIdentity, uncertainBuilder); err != nil {
		t.Fatalf("session request with a lost response: %v", err)
	}
	var uncertain sessionJSON
	if err := json.Unmarshal(uncertainOutput.Bytes(), &uncertain); err != nil {
		t.Fatalf("decode uncertain request JSON %q: %v", uncertainOutput.String(), err)
	}
	if uncertain.SessionID == "" || uncertain.State != "unknown" || !uncertain.OutcomeUnknown || uncertain.Authorization != "" {
		t.Fatalf("unexpected uncertain request result: %+v", uncertain)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 1 || pending[0].SessionID != uncertain.SessionID {
		t.Fatalf("uncertain request was not safely recoverable: %+v, %v", pending, err)
	}
	var cancelUncertain bytes.Buffer
	if err := runWith(ctx, []string{"session", "cancel", "--pair-id", pairing.PairID, "--session-id", uncertain.SessionID}, strings.NewReader(""), &cancelUncertain, store, loadClientIdentity, clientBuild); err != nil {
		t.Fatalf("cancel uncertain session request: %v", err)
	}

	changedIdentity := newCLISigner(t)
	if err := store.Upsert(devicelist.Device{
		PairID: pairing.PairID, HostID: changedIdentity.deviceID, HostPublicKey: changedIdentity.publicKey,
		DirectoryURL: server.URL, DisplayName: "Lab PC", AddedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	var changedOutput bytes.Buffer
	if err := runWith(ctx, []string{"session", "request", "--pair-id", pairing.PairID}, strings.NewReader(""), &changedOutput, store, loadClientIdentity, clientBuild); err == nil || !strings.Contains(err.Error(), "host identity has changed") {
		t.Fatalf("request using a changed saved host identity = %v", err)
	}
	pending, err = host.PendingSessions(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("changed saved host identity created a challenge: %+v, %v", pending, err)
	}
}

type dropFinalSessionResponse struct {
	next http.RoundTripper
}

func (transport *dropFinalSessionResponse) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.next.RoundTrip(request)
	if err != nil || !strings.HasSuffix(request.URL.Path, "/v1/sessions/request") {
		return response, err
	}
	_ = response.Body.Close()
	return nil, errors.New("simulated lost session request response")
}
