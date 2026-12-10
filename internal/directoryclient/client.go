// Package directoryclient is the signed HTTP client for AeroDesk's native
// device directory. It keeps private key material behind the Signer interface.
package directoryclient

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/directory"
	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
)

const (
	invitationLifetime = 5 * time.Minute
	maxResponseBytes   = 1 << 20
	defaultTimeout     = 15 * time.Second
)

var (
	ErrInvalidIdentity = errors.New("directory client identity is invalid")
	ErrInvalidEndpoint = errors.New("directory endpoint must use HTTPS or loopback HTTP")
	ErrInvalidArgument = errors.New("invalid directory client argument")
	ErrInvalidResponse = errors.New("invalid directory API response")
)

// Signer exposes only the public identity and signing operation required by
// the directory API. Implementations should keep private key bytes in the OS
// secure store and perform signing without exporting them.
type Signer interface {
	PublicKey() []byte
	DeviceID() string
	Sign(message []byte) []byte
}

// Option configures a Client.
type Option func(*clientConfig) error

type clientConfig struct {
	httpClient *http.Client
}

// WithHTTPClient supplies a transport configuration, for example a custom
// root certificate pool. Redirects are disabled on a cloned client so signed
// POST requests are never replayed to a redirect target.
func WithHTTPClient(client *http.Client) Option {
	return func(config *clientConfig) error {
		if client == nil {
			return errors.New("directory HTTP client is nil")
		}
		config.httpClient = client
		return nil
	}
}

// HTTPError reports a non-success HTTP status without exposing the response
// body, which is controlled by the remote directory.
type HTTPError struct {
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("directory API returned HTTP %d", e.StatusCode)
}

// Client signs directory requests with one native device identity.
type Client struct {
	baseURL   *url.URL
	identity  Signer
	publicKey []byte
	deviceID  string
	http      *http.Client
	now       func() time.Time
}

// New constructs a client. baseURL is the directory mount, such as
// https://relay.example/api/directory. Plain HTTP is accepted only for
// localhost or an IP loopback address, which supports local virtual tests.
func New(baseURL string, identity Signer, options ...Option) (*Client, error) {
	if identity == nil {
		return nil, ErrInvalidIdentity
	}
	publicKey := identity.PublicKey()
	if len(publicKey) != ed25519.PublicKeySize {
		return nil, ErrInvalidIdentity
	}
	digest := sha256.Sum256(publicKey)
	deviceID := hex.EncodeToString(digest[:])
	if identity.DeviceID() != deviceID {
		return nil, ErrInvalidIdentity
	}

	parsed, err := url.Parse(baseURL)
	if err != nil || parsed == nil || parsed.Opaque != "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Hostname() == "" {
		return nil, ErrInvalidEndpoint
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		host := parsed.Hostname()
		ip := net.ParseIP(host)
		if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, ErrInvalidEndpoint
		}
	default:
		return nil, ErrInvalidEndpoint
	}
	if parsed.RawPath != "" {
		return nil, ErrInvalidEndpoint
	}

	config := clientConfig{}
	for _, option := range options {
		if option == nil {
			return nil, errors.New("directory client option is nil")
		}
		if err := option(&config); err != nil {
			return nil, err
		}
	}
	httpClient := &http.Client{Timeout: defaultTimeout}
	if config.httpClient != nil {
		clone := *config.httpClient
		if clone.Timeout == 0 {
			clone.Timeout = defaultTimeout
		}
		httpClient = &clone
	}
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	return &Client{
		baseURL:   parsed,
		identity:  identity,
		publicKey: append([]byte(nil), publicKey...),
		deviceID:  deviceID,
		http:      httpClient,
		now:       time.Now,
	}, nil
}

// DeviceID returns the lowercase SHA-256 identity identifier.
func (c *Client) DeviceID() string { return c.deviceID }

// Invitation is a newly created, one-time host pairing code. The caller is
// responsible for displaying or transferring Code securely to the client.
type Invitation struct {
	Code      string
	ExpiresAt time.Time
	State     string
}

// Pairing is the result of redeeming an invitation. HostPublicKey is returned
// only after the host-signed invitation transcript has been verified.
type Pairing struct {
	PairID                  string
	HostID                  string
	HostPublicKey           []byte
	ClientID                string
	HostInvitationRequestID string
	HostInvitationExpiresAt time.Time
	State                   string
}

// PairingStatus is the directory's view of a client pairing.
type PairingStatus struct {
	PairID        string
	HostID        string
	HostPublicKey []byte
	State         string
	Presence      string
	LastSeen      time.Time
}

// Device is a client device paired with this host identity.
type Device struct {
	PairID          string
	ClientID        string
	ClientPublicKey []byte
	State           string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// DeviceList contains the host presence and all retained pair records.
type DeviceList struct {
	HostID   string
	Presence string
	LastSeen time.Time
	Devices  []Device
}

// Presence is the result of a signed host heartbeat.
type Presence struct {
	HostID   string
	Presence string
	LastSeen time.Time
}

type Session struct {
	SessionID     string
	PairID        string
	ClientID      string
	HostID        string
	State         string
	ExpiresAt     time.Time
	Authorization string
}

// SessionRequestOutcomeUnknownError means the request reached the directory
// boundary but its final response could not be trusted. The challenge ID is
// safe to query or cancel; callers must not immediately submit a second request.
type SessionRequestOutcomeUnknownError struct {
	Session Session
}

func (e *SessionRequestOutcomeUnknownError) Error() string {
	return "session request outcome is unknown; query or cancel the returned session before retrying"
}

// BootstrapHost registers this identity using the one-time shared host key.
// The host key is sent only in this request's Authorization header.
func (c *Client) BootstrapHost(ctx context.Context, hostKey string) (string, error) {
	if len(hostKey) < 32 || strings.TrimSpace(hostKey) != hostKey || strings.ContainsAny(hostKey, "\r\n") {
		return "", ErrInvalidArgument
	}
	requestID, err := newRequestID()
	if err != nil {
		return "", err
	}
	request := struct {
		PublicKey string `json:"publicKey"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}{
		PublicKey: encodePublicKey(c.publicKey),
		RequestID: requestID,
		Signature: c.sign("bootstrap-host", requestID, c.deviceID),
	}
	var response struct {
		HostID string `json:"hostId"`
	}
	if err := c.post(ctx, "/v1/hosts/bootstrap", hostKey, request, &response); err != nil {
		return "", err
	}
	if response.HostID != c.deviceID {
		return "", ErrInvalidResponse
	}
	return response.HostID, nil
}

// CreateInvitation creates a short-lived, single-use pairing code.
func (c *Client) CreateInvitation(ctx context.Context, expiresAt time.Time) (Invitation, error) {
	now := c.now().UTC()
	expiresUnix := expiresAt.UTC().Unix()
	if expiresUnix <= now.Unix() || expiresUnix > now.Add(invitationLifetime).Unix() {
		return Invitation{}, ErrInvalidArgument
	}
	codeBytes := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, codeBytes); err != nil {
		return Invitation{}, fmt.Errorf("generate invitation code: %w", err)
	}
	code := base64.RawURLEncoding.EncodeToString(codeBytes)
	requestID, err := newRequestID()
	if err != nil {
		return Invitation{}, err
	}
	request := struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		Code      string `json:"code"`
		ExpiresAt int64  `json:"expiresAt"`
		Signature string `json:"signature"`
	}{
		HostID:    c.deviceID,
		RequestID: requestID,
		Code:      code,
		ExpiresAt: expiresUnix,
		Signature: c.sign("create-invitation", c.deviceID, requestID, code, fmt.Sprint(expiresUnix)),
	}
	var response struct {
		ExpiresAt time.Time `json:"expiresAt"`
		State     string    `json:"state"`
	}
	if err := c.post(ctx, "/v1/pairings", "", request, &response); err != nil {
		return Invitation{}, err
	}
	if response.State != "waiting" || response.ExpiresAt.Unix() != expiresUnix {
		return Invitation{}, ErrInvalidResponse
	}
	return Invitation{Code: code, ExpiresAt: response.ExpiresAt, State: response.State}, nil
}

// RedeemInvitation exchanges a pairing code for a pending client pairing.
// It verifies that the returned host key matches HostID and signed the exact
// invitation transcript before returning that key to the caller.
func (c *Client) RedeemInvitation(ctx context.Context, code string) (Pairing, error) {
	codeBytes, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil || len(codeBytes) != 24 || base64.RawURLEncoding.EncodeToString(codeBytes) != code {
		return Pairing{}, ErrInvalidArgument
	}
	requestID := redemptionRequestID(code, c.deviceID)
	request := struct {
		Code            string `json:"code"`
		ClientPublicKey string `json:"clientPublicKey"`
		RequestID       string `json:"requestId"`
		Signature       string `json:"signature"`
	}{
		Code:            code,
		ClientPublicKey: encodePublicKey(c.publicKey),
		RequestID:       requestID,
		Signature:       c.sign("redeem-invitation", requestID, code, c.deviceID),
	}
	var response struct {
		PairID                  string    `json:"pairId"`
		HostID                  string    `json:"hostId"`
		HostPublicKey           string    `json:"hostPublicKey"`
		HostInvitationRequestID string    `json:"hostInvitationRequestId"`
		HostInvitationExpiresAt time.Time `json:"hostInvitationExpiresAt"`
		HostInvitationSignature string    `json:"hostInvitationSignature"`
		ClientID                string    `json:"clientId"`
		State                   string    `json:"state"`
	}
	if err := c.post(ctx, "/v1/pairings/redeem", "", request, &response); err != nil {
		return Pairing{}, err
	}
	hostKey, err := decodePublicKey(response.HostPublicKey)
	if err != nil || !validHexID(response.HostID, ed25519.PublicKeySize) ||
		identityID(hostKey) != response.HostID || !validHexID(response.PairID, 16) ||
		response.ClientID != c.deviceID || !validRequestID(response.HostInvitationRequestID) ||
		response.State != "pending" || response.HostInvitationExpiresAt.IsZero() {
		return Pairing{}, ErrInvalidResponse
	}
	hostSignature, err := base64.RawStdEncoding.DecodeString(response.HostInvitationSignature)
	if err != nil || len(hostSignature) != ed25519.SignatureSize ||
		base64.RawStdEncoding.EncodeToString(hostSignature) != response.HostInvitationSignature ||
		!ed25519.Verify(hostKey, directory.SigningMessage(
			"create-invitation", response.HostID, response.HostInvitationRequestID,
			code, fmt.Sprint(response.HostInvitationExpiresAt.Unix()),
		), hostSignature) {
		return Pairing{}, ErrInvalidResponse
	}
	return Pairing{
		PairID:                  response.PairID,
		HostID:                  response.HostID,
		HostPublicKey:           append([]byte(nil), hostKey...),
		ClientID:                response.ClientID,
		HostInvitationRequestID: response.HostInvitationRequestID,
		HostInvitationExpiresAt: response.HostInvitationExpiresAt,
		State:                   response.State,
	}, nil
}

// ApprovePairing explicitly approves a pending client pair on this host.
func (c *Client) ApprovePairing(ctx context.Context, pairID string) error {
	return c.transitionPairing(ctx, "/v1/pairings/approve", "pairing-approve", pairID, "approved")
}

// RevokePairing revokes a previously registered client pair on this host.
func (c *Client) RevokePairing(ctx context.Context, pairID string) error {
	return c.transitionPairing(ctx, "/v1/pairings/revoke", "pairing-revoke", pairID, "revoked")
}

func (c *Client) transitionPairing(ctx context.Context, endpoint, action, pairID, expectedState string) error {
	if !validHexID(pairID, 16) {
		return ErrInvalidArgument
	}
	requestID, err := newRequestID()
	if err != nil {
		return err
	}
	request := struct {
		HostID    string `json:"hostId"`
		PairID    string `json:"pairId"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}{
		HostID:    c.deviceID,
		PairID:    pairID,
		RequestID: requestID,
		Signature: c.sign(action, c.deviceID, pairID, requestID),
	}
	var response struct {
		PairID string `json:"pairId"`
		State  string `json:"state"`
	}
	if err := c.post(ctx, endpoint, "", request, &response); err != nil {
		return err
	}
	if response.PairID != pairID || response.State != expectedState {
		return ErrInvalidResponse
	}
	return nil
}

// PairingStatus returns the directory state for a pair owned by this client.
func (c *Client) PairingStatus(ctx context.Context, pairID string) (PairingStatus, error) {
	if !validHexID(pairID, 16) {
		return PairingStatus{}, ErrInvalidArgument
	}
	requestID, err := newRequestID()
	if err != nil {
		return PairingStatus{}, err
	}
	request := struct {
		PairID    string `json:"pairId"`
		ClientID  string `json:"clientId"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}{
		PairID:    pairID,
		ClientID:  c.deviceID,
		RequestID: requestID,
		Signature: c.sign("pairing-status", pairID, c.deviceID, requestID),
	}
	var response struct {
		PairID        string    `json:"pairId"`
		HostID        string    `json:"hostId"`
		HostPublicKey string    `json:"hostPublicKey"`
		State         string    `json:"state"`
		Presence      string    `json:"presence"`
		LastSeen      time.Time `json:"lastSeen"`
	}
	if err := c.post(ctx, "/v1/pairings/status", "", request, &response); err != nil {
		return PairingStatus{}, err
	}
	hostKey, err := decodePublicKey(response.HostPublicKey)
	if err != nil || response.PairID != pairID || !validHexID(response.HostID, ed25519.PublicKeySize) ||
		identityID(hostKey) != response.HostID || !validPairState(response.State) || !validPresence(response.Presence) {
		return PairingStatus{}, ErrInvalidResponse
	}
	return PairingStatus{
		PairID: pairID, HostID: response.HostID, HostPublicKey: hostKey,
		State: response.State, Presence: response.Presence, LastSeen: response.LastSeen,
	}, nil
}

// ListDevices returns the pairs registered to this host identity.
func (c *Client) ListDevices(ctx context.Context) (DeviceList, error) {
	requestID, err := newRequestID()
	if err != nil {
		return DeviceList{}, err
	}
	request := struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}{
		HostID: c.deviceID, RequestID: requestID,
		Signature: c.sign("list-devices", c.deviceID, requestID),
	}
	var response struct {
		HostID   string    `json:"hostId"`
		Presence string    `json:"presence"`
		LastSeen time.Time `json:"lastSeen"`
		Devices  []struct {
			PairID          string    `json:"pairId"`
			ClientID        string    `json:"clientId"`
			ClientPublicKey string    `json:"clientPublicKey"`
			State           string    `json:"state"`
			CreatedAt       time.Time `json:"createdAt"`
			UpdatedAt       time.Time `json:"updatedAt"`
		} `json:"devices"`
	}
	if err := c.post(ctx, "/v1/devices", "", request, &response); err != nil {
		return DeviceList{}, err
	}
	if response.HostID != c.deviceID || !validPresence(response.Presence) || response.Devices == nil {
		return DeviceList{}, ErrInvalidResponse
	}
	devices := make([]Device, 0, len(response.Devices))
	for _, item := range response.Devices {
		clientKey, err := decodePublicKey(item.ClientPublicKey)
		if err != nil || identityID(clientKey) != item.ClientID || !validHexID(item.PairID, 16) || !validPairState(item.State) {
			return DeviceList{}, ErrInvalidResponse
		}
		devices = append(devices, Device{
			PairID: item.PairID, ClientID: item.ClientID,
			ClientPublicKey: append([]byte(nil), clientKey...), State: item.State,
			CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
		})
	}
	return DeviceList{
		HostID: response.HostID, Presence: response.Presence,
		LastSeen: response.LastSeen, Devices: devices,
	}, nil
}

// Heartbeat records this host identity as online.
func (c *Client) Heartbeat(ctx context.Context) (Presence, error) {
	issuedAt := c.now().UTC().Unix()
	requestID, err := newRequestID()
	if err != nil {
		return Presence{}, err
	}
	request := struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		IssuedAt  int64  `json:"issuedAt"`
		Signature string `json:"signature"`
	}{
		HostID: c.deviceID, RequestID: requestID, IssuedAt: issuedAt,
		Signature: c.sign("presence", c.deviceID, requestID, fmt.Sprint(issuedAt)),
	}
	var response struct {
		HostID   string    `json:"hostId"`
		Presence string    `json:"presence"`
		LastSeen time.Time `json:"lastSeen"`
	}
	if err := c.post(ctx, "/v1/presence", "", request, &response); err != nil {
		return Presence{}, err
	}
	if response.HostID != c.deviceID || response.Presence != "online" || response.LastSeen.Unix() != issuedAt {
		return Presence{}, ErrInvalidResponse
	}
	return Presence{HostID: response.HostID, Presence: response.Presence, LastSeen: response.LastSeen}, nil
}

// RequestSession creates a server-issued challenge, signs its session ID and
// both client/server nonces, then places the paired session in the host queue.
func (c *Client) RequestSession(ctx context.Context, pairID string) (Session, error) {
	return c.RequestSessionForHost(ctx, pairID, "", nil)
}

// RequestSessionForHost also requires the current directory pairing to match
// the locally saved host identity before it creates a session challenge.
func (c *Client) RequestSessionForHost(ctx context.Context, pairID, expectedHostID string, expectedHostPublicKey []byte) (Session, error) {
	if !validHexID(pairID, 16) {
		return Session{}, ErrInvalidArgument
	}
	status, err := c.PairingStatus(ctx, pairID)
	if err != nil {
		return Session{}, err
	}
	if status.State != "approved" || status.HostID == "" {
		return Session{}, ErrInvalidArgument
	}
	if expectedHostID != "" && (status.HostID != expectedHostID || !ed25519.PublicKey(expectedHostPublicKey).Equal(ed25519.PublicKey(status.HostPublicKey))) {
		return Session{}, ErrInvalidArgument
	}
	clientNonce, err := newNonce()
	if err != nil {
		return Session{}, err
	}
	requestID, err := newRequestID()
	if err != nil {
		return Session{}, err
	}
	issuedAt := c.now().UTC().Unix()
	challengeRequest := struct {
		PairID      string `json:"pairId"`
		ClientID    string `json:"clientId"`
		ClientNonce string `json:"clientNonce"`
		RequestID   string `json:"requestId"`
		IssuedAt    int64  `json:"issuedAt"`
		Signature   string `json:"signature"`
	}{
		PairID: pairID, ClientID: c.deviceID, ClientNonce: clientNonce,
		RequestID: requestID, IssuedAt: issuedAt,
		Signature: c.sign("session-challenge", pairID, c.deviceID, clientNonce, requestID, fmt.Sprint(issuedAt)),
	}
	var challenge struct {
		SessionID   string `json:"sessionId"`
		PairID      string `json:"pairId"`
		ClientID    string `json:"clientId"`
		HostID      string `json:"hostId"`
		ClientNonce string `json:"clientNonce"`
		ServerNonce string `json:"serverNonce"`
		ExpiresAt   int64  `json:"expiresAt"`
		State       string `json:"state"`
	}
	if err := c.post(ctx, "/v1/sessions/challenge", "", challengeRequest, &challenge); err != nil {
		return Session{}, err
	}
	expiresAt := time.Unix(challenge.ExpiresAt, 0).UTC()
	if !validHexID(challenge.SessionID, 16) || challenge.PairID != pairID ||
		challenge.ClientID != c.deviceID || challenge.HostID != status.HostID ||
		challenge.ClientNonce != clientNonce || !validHexID(challenge.ServerNonce, 32) ||
		challenge.State != "challenge" || !expiresAt.After(c.now()) || expiresAt.After(c.now().Add(2*time.Minute)) {
		return Session{}, ErrInvalidResponse
	}
	requestID, err = newRequestID()
	if err != nil {
		return Session{}, err
	}
	request := struct {
		SessionID   string `json:"sessionId"`
		PairID      string `json:"pairId"`
		ClientID    string `json:"clientId"`
		HostID      string `json:"hostId"`
		ClientNonce string `json:"clientNonce"`
		ServerNonce string `json:"serverNonce"`
		ExpiresAt   int64  `json:"expiresAt"`
		RequestID   string `json:"requestId"`
		Signature   string `json:"signature"`
	}{
		SessionID: challenge.SessionID, PairID: pairID, ClientID: c.deviceID,
		HostID: status.HostID, ClientNonce: clientNonce, ServerNonce: challenge.ServerNonce,
		ExpiresAt: challenge.ExpiresAt, RequestID: requestID,
		Signature: c.sign("session-request", challenge.SessionID, c.deviceID, status.HostID,
			pairID, clientNonce, challenge.ServerNonce, fmt.Sprint(challenge.ExpiresAt), requestID),
	}
	var response struct {
		SessionID string `json:"sessionId"`
		PairID    string `json:"pairId"`
		State     string `json:"state"`
		ExpiresAt int64  `json:"expiresAt"`
	}
	uncertain := Session{
		SessionID: challenge.SessionID, PairID: pairID, ClientID: c.deviceID,
		HostID: status.HostID, State: "unknown", ExpiresAt: expiresAt,
	}
	if err := c.post(ctx, "/v1/sessions/request", "", request, &response); err != nil {
		return uncertain, &SessionRequestOutcomeUnknownError{Session: uncertain}
	}
	if response.SessionID != challenge.SessionID || response.PairID != pairID || response.State != "pending" || response.ExpiresAt != challenge.ExpiresAt {
		return uncertain, &SessionRequestOutcomeUnknownError{Session: uncertain}
	}
	return Session{
		SessionID: response.SessionID, PairID: pairID, ClientID: c.deviceID,
		HostID: status.HostID, State: response.State, ExpiresAt: expiresAt,
	}, nil
}

// PendingSessions returns fresh, server-signed host approval challenges.
func (c *Client) PendingSessions(ctx context.Context) ([]sessionauth.ApprovalChallenge, error) {
	requestID, err := newRequestID()
	if err != nil {
		return nil, err
	}
	issuedAt := c.now().UTC().Unix()
	request := struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		IssuedAt  int64  `json:"issuedAt"`
		Signature string `json:"signature"`
	}{
		HostID: c.deviceID, RequestID: requestID, IssuedAt: issuedAt,
		Signature: c.sign("session-pending", c.deviceID, requestID, fmt.Sprint(issuedAt)),
	}
	var response struct {
		HostID   string                          `json:"hostId"`
		Sessions []sessionauth.ApprovalChallenge `json:"sessions"`
	}
	if err := c.post(ctx, "/v1/sessions/pending", "", request, &response); err != nil {
		return nil, err
	}
	if response.HostID != c.deviceID || response.Sessions == nil {
		return nil, ErrInvalidResponse
	}
	publicKey, err := c.SessionPublicKey(ctx)
	if err != nil {
		return nil, err
	}
	for _, challenge := range response.Sessions {
		if challenge.HostID != c.deviceID || sessionauth.VerifyApprovalChallenge(publicKey, challenge, c.now()) != nil {
			return nil, ErrInvalidResponse
		}
	}
	return response.Sessions, nil
}

// DecideSession signs a one-time server challenge with the host device key.
// A bearer authorization is returned only when this specific session is approved.
func (c *Client) DecideSession(ctx context.Context, challenge sessionauth.ApprovalChallenge, approve bool) (Session, error) {
	publicKey, err := c.SessionPublicKey(ctx)
	if err != nil {
		return Session{}, err
	}
	if challenge.HostID != c.deviceID || sessionauth.VerifyApprovalChallengeSignature(publicKey, challenge) != nil {
		return Session{}, ErrInvalidArgument
	}
	decision := "deny"
	if approve {
		decision = "approve"
	}
	requestID := sessionDecisionRequestID(challenge.SessionID, c.deviceID, decision)
	request := struct {
		RequestID     string                        `json:"requestId"`
		Decision      string                        `json:"decision"`
		Challenge     sessionauth.ApprovalChallenge `json:"challenge"`
		HostSignature string                        `json:"hostSignature"`
	}{
		RequestID: requestID, Decision: decision, Challenge: challenge,
		HostSignature: c.signRaw(sessionauth.DecisionMessage(challenge, decision)),
	}
	var response struct {
		SessionID     string `json:"sessionId"`
		State         string `json:"state"`
		ExpiresAt     int64  `json:"expiresAt"`
		Authorization string `json:"authorization"`
	}
	if err := c.post(ctx, "/v1/sessions/decision", "", request, &response); err != nil {
		return Session{}, err
	}
	wantState := "denied"
	if approve {
		wantState = "approved"
	}
	if response.SessionID != challenge.SessionID || response.State != wantState {
		return Session{}, ErrInvalidResponse
	}
	result := Session{
		SessionID: challenge.SessionID, PairID: challenge.PairID, ClientID: challenge.ClientID,
		HostID: challenge.HostID, State: response.State, ExpiresAt: time.Unix(response.ExpiresAt, 0).UTC(),
	}
	if approve {
		claims, err := sessionauth.Verify(publicKey, response.Authorization, "host", c.now())
		if err != nil || claims.SessionID != challenge.SessionID || claims.PairID != challenge.PairID ||
			claims.ClientID != challenge.ClientID || claims.HostID != challenge.HostID ||
			claims.ClientNonce != challenge.ClientNonce || claims.ServerNonce != challenge.ServerNonce ||
			claims.HostNonce != challenge.HostNonce || claims.Approval != "approved" || claims.ExpiresAt != response.ExpiresAt {
			return Session{}, ErrInvalidResponse
		}
		result.Authorization = response.Authorization
	}
	return result, nil
}

func sessionDecisionRequestID(sessionID, hostID, decision string) string {
	digest := sha256.Sum256([]byte("aerodesk-session-decision-request-v1\n" + sessionID + "\n" + hostID + "\n" + decision))
	return hex.EncodeToString(digest[:16])
}

// SessionStatus lets the paired client obtain only its own audience-bound
// authorization after approval.
func (c *Client) SessionStatus(ctx context.Context, sessionID, pairID string) (Session, error) {
	if !validHexID(sessionID, 16) || !validHexID(pairID, 16) {
		return Session{}, ErrInvalidArgument
	}
	requestID, err := newRequestID()
	if err != nil {
		return Session{}, err
	}
	issuedAt := c.now().UTC().Unix()
	request := struct {
		SessionID string `json:"sessionId"`
		PairID    string `json:"pairId"`
		ClientID  string `json:"clientId"`
		RequestID string `json:"requestId"`
		IssuedAt  int64  `json:"issuedAt"`
		Signature string `json:"signature"`
	}{
		SessionID: sessionID, PairID: pairID, ClientID: c.deviceID, RequestID: requestID, IssuedAt: issuedAt,
		Signature: c.sign("session-status", sessionID, pairID, c.deviceID, requestID, fmt.Sprint(issuedAt)),
	}
	var response struct {
		SessionID     string `json:"sessionId"`
		PairID        string `json:"pairId"`
		State         string `json:"state"`
		ExpiresAt     int64  `json:"expiresAt"`
		Authorization string `json:"authorization"`
	}
	if err := c.post(ctx, "/v1/sessions/status", "", request, &response); err != nil {
		return Session{}, err
	}
	if response.SessionID != sessionID || response.PairID != pairID || !validSessionState(response.State) {
		return Session{}, ErrInvalidResponse
	}
	result := Session{SessionID: sessionID, PairID: pairID, ClientID: c.deviceID, State: response.State, ExpiresAt: time.Unix(response.ExpiresAt, 0).UTC()}
	if response.State == "approved" {
		publicKey, err := c.SessionPublicKey(ctx)
		if err != nil {
			return Session{}, err
		}
		claims, err := sessionauth.Verify(publicKey, response.Authorization, "viewer", c.now())
		if err != nil || claims.SessionID != sessionID || claims.PairID != pairID || claims.ClientID != c.deviceID ||
			claims.Approval != "approved" || claims.ExpiresAt != response.ExpiresAt {
			return Session{}, ErrInvalidResponse
		}
		result.HostID = claims.HostID
		result.Authorization = response.Authorization
	}
	return result, nil
}

// EndSession revokes a session using the paired device identity that owns the
// caller's audience. Pair revocation and session end both close active relay peers.
func (c *Client) EndSession(ctx context.Context, sessionID, pairID, actorRole string) error {
	if !validHexID(sessionID, 16) || !validHexID(pairID, 16) ||
		(actorRole != "host" && actorRole != "viewer") {
		return ErrInvalidArgument
	}
	requestID, err := newRequestID()
	if err != nil {
		return err
	}
	issuedAt := c.now().UTC().Unix()
	request := struct {
		SessionID string `json:"sessionId"`
		PairID    string `json:"pairId"`
		ActorID   string `json:"actorId"`
		ActorRole string `json:"actorRole"`
		RequestID string `json:"requestId"`
		IssuedAt  int64  `json:"issuedAt"`
		Signature string `json:"signature"`
	}{
		SessionID: sessionID, PairID: pairID, ActorID: c.deviceID, ActorRole: actorRole,
		RequestID: requestID, IssuedAt: issuedAt,
		Signature: c.sign("session-end", sessionID, pairID, actorRole, c.deviceID, requestID, fmt.Sprint(issuedAt)),
	}
	var response struct {
		SessionID string `json:"sessionId"`
		State     string `json:"state"`
	}
	if err := c.post(ctx, "/v1/sessions/end", "", request, &response); err != nil {
		return err
	}
	if response.SessionID != sessionID || response.State != "ended" {
		return ErrInvalidResponse
	}
	return nil
}

func (c *Client) SessionPublicKey(ctx context.Context) (ed25519.PublicKey, error) {
	var response struct {
		PublicKey string `json:"publicKey"`
	}
	if err := c.get(ctx, "/v1/session-key", &response); err != nil {
		return nil, err
	}
	return decodePublicKey(response.PublicKey)
}

func (c *Client) sign(action string, fields ...string) string {
	return base64.RawStdEncoding.EncodeToString(c.identity.Sign(directory.SigningMessage(action, fields...)))
}

func (c *Client) signRaw(message []byte) string {
	return base64.RawStdEncoding.EncodeToString(c.identity.Sign(message))
}

func (c *Client) post(ctx context.Context, endpoint, bearer string, body, response any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode directory request: %w", err)
	}
	u := *c.baseURL
	u.Path = strings.TrimRight(u.Path, "/") + endpoint
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create directory request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("directory request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &HTTPError{StatusCode: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read directory response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return ErrInvalidResponse
	}
	if err := json.Unmarshal(data, response); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	return nil
}

func (c *Client) get(ctx context.Context, endpoint string, response any) error {
	if !strings.HasPrefix(endpoint, "/v1/") {
		return ErrInvalidArgument
	}
	u := *c.baseURL
	u.Path = strings.TrimRight(u.Path, "/") + endpoint
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return fmt.Errorf("create directory request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("directory request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &HTTPError{StatusCode: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read directory response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return ErrInvalidResponse
	}
	if err := json.Unmarshal(data, response); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	return nil
}

func newRequestID() (string, error) {
	data := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, data); err != nil {
		return "", fmt.Errorf("generate directory request ID: %w", err)
	}
	return hex.EncodeToString(data), nil
}

func newNonce() (string, error) {
	data := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, data); err != nil {
		return "", fmt.Errorf("generate session nonce: %w", err)
	}
	return hex.EncodeToString(data), nil
}

func redemptionRequestID(code, clientID string) string {
	digest := sha256.Sum256([]byte("aerodesk-directory-redeem-request-v1\n" + code + "\n" + clientID))
	return hex.EncodeToString(digest[:16])
}

func encodePublicKey(key []byte) string {
	return base64.RawStdEncoding.EncodeToString(key)
}

func decodePublicKey(encoded string) (ed25519.PublicKey, error) {
	key, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil || len(key) != ed25519.PublicKeySize || base64.RawStdEncoding.EncodeToString(key) != encoded {
		return nil, ErrInvalidResponse
	}
	return ed25519.PublicKey(key), nil
}

func identityID(key []byte) string {
	digest := sha256.Sum256(key)
	return hex.EncodeToString(digest[:])
}

func validHexID(value string, byteLength int) bool {
	if len(value) != byteLength*2 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func validRequestID(value string) bool { return validHexID(value, 16) }

func validPairState(state string) bool {
	return state == "pending" || state == "approved" || state == "revoked"
}

func validPresence(presence string) bool { return presence == "online" || presence == "offline" }

func validSessionState(state string) bool {
	switch state {
	case "pending", "approved", "denied", "ended", "revoked", "expired":
		return true
	default:
		return false
	}
}
