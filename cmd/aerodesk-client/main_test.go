package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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
