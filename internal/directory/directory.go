// Package directory implements the persistent public-key pairing directory
// used by native AeroDesk clients. It never persists private keys or accepts
// browser session bearer tokens as authentication.
package directory

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	stateVersion       = 2
	inviteLifetime     = 5 * time.Minute
	presenceTTL        = 90 * time.Second
	requestLifetime    = 10 * time.Minute
	maxStateBytes      = 16 << 20
	maxBodyBytes       = 8 << 10
	maxHosts           = 1024
	maxInvites         = 4096
	maxInvitesPerHost  = 128
	maxPairings        = 4096
	maxPairingsHost    = 256
	maxRequests        = 16384
	maxRequestsPerHost = 1024
	pairingRetention   = 30 * 24 * time.Hour
	hostRetention      = 180 * 24 * time.Hour
)

var (
	errInvalid      = errors.New("invalid request")
	errUnauthorized = errors.New("unauthorized")
	errNotFound     = errors.New("not found")
	errConflict     = errors.New("state conflict")
	errExpired      = errors.New("expired")
	errCapacity     = errors.New("directory capacity reached")
	// errNoStateChange marks a read-only idempotent replay, which needs no quota admission or write.
	errNoStateChange = errors.New("no directory state change")
)

type state struct {
	Version      int                     `json:"version"`
	Hosts        map[string]hostRecord   `json:"hosts"`
	Invites      map[string]invitation   `json:"invites"`
	Pairings     map[string]pairing      `json:"pairings"`
	Requests     map[string]time.Time    `json:"requests"`
	RequestHosts map[string]string       `json:"requestHosts,omitempty"`
	Redeems      map[string]redeemRecord `json:"redeems,omitempty"`
}

type hostRecord struct {
	PublicKey string    `json:"publicKey"`
	CreatedAt time.Time `json:"createdAt"`
	LastSeen  time.Time `json:"lastSeen,omitempty"`
}

type invitation struct {
	HostID    string    `json:"hostId"`
	CodeHash  string    `json:"codeHash"`
	RequestID string    `json:"requestId"`
	ExpiresAt time.Time `json:"expiresAt"`
	Signature string    `json:"signature"`
}

type pairing struct {
	ID        string    `json:"id"`
	HostID    string    `json:"hostId"`
	ClientID  string    `json:"clientId"`
	ClientKey string    `json:"clientPublicKey"`
	State     string    `json:"state"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type redeemRecord struct {
	CodeHash string         `json:"codeHash"`
	ClientID string         `json:"clientId"`
	Response redeemResponse `json:"response"`
}

type redeemResponse struct {
	PairID                  string    `json:"pairId"`
	HostID                  string    `json:"hostId"`
	HostPublicKey           string    `json:"hostPublicKey"`
	HostInvitationRequestID string    `json:"hostInvitationRequestId"`
	HostInvitationExpiresAt time.Time `json:"hostInvitationExpiresAt"`
	HostInvitationSignature string    `json:"hostInvitationSignature"`
	ClientID                string    `json:"clientId"`
	State                   string    `json:"state"`
}

// Service is a single-process, durable device directory. Deployments that
// need multiple relay replicas must replace this file store with a shared
// transactional store before scaling out.
type Service struct {
	mu                  sync.Mutex
	path                string
	hostKeyHash         [sha256.Size]byte
	data                state
	now                 func() time.Time
	sessionKey          ed25519.PrivateKey
	sessionChallenges   map[string]sessionChallenge
	sessions            map[string]*sessionRecord
	seenSessionRequests map[string]time.Time
	sessionInvalidator  func(string)
}

// Open loads or initializes a directory file. The file contains public keys,
// pairing state, and presence timestamps only.
func Open(path, hostKey string) (*Service, error) {
	if len(hostKey) < 32 {
		return nil, errors.New("AERODESK_HOST_KEY must contain at least 32 characters")
	}
	if path == "" {
		return nil, errors.New("directory path is required")
	}
	sessionKey, err := loadSessionSigningKey(path + ".session-key")
	if err != nil {
		return nil, fmt.Errorf("load session signing key: %w", err)
	}
	s := &Service{
		path: path, hostKeyHash: sha256.Sum256([]byte(hostKey)), now: time.Now,
		sessionKey: sessionKey, sessionChallenges: make(map[string]sessionChallenge),
		sessions: make(map[string]*sessionRecord), seenSessionRequests: make(map[string]time.Time),
	}
	s.data = emptyState()
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func emptyState() state {
	return state{Version: stateVersion, Hosts: map[string]hostRecord{}, Invites: map[string]invitation{}, Pairings: map[string]pairing{}, Requests: map[string]time.Time{}, RequestHosts: map[string]string{}, Redeems: map[string]redeemRecord{}}
}

// Handler serves the versioned JSON API beneath /v1.
func (s *Service) Handler() http.Handler { return http.HandlerFunc(s.serveHTTP) }

// SigningMessage is the canonical Ed25519 message format for native clients.
// Values used by the API are constrained to base64url, lowercase hex, decimal
// integers, or fixed status strings, so newline separation is unambiguous.
func SigningMessage(action string, fields ...string) []byte {
	parts := append([]string{"aerodesk-directory-v1", action}, fields...)
	return []byte(strings.Join(parts, "\n"))
}

func deviceID(publicKey ed25519.PublicKey) string {
	h := sha256.Sum256(publicKey)
	return hex.EncodeToString(h[:])
}

func validID(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func validRequestID(value string) bool {
	if len(value) != 32 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func decodeKey(value string) (ed25519.PublicKey, error) {
	key, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil || len(key) != ed25519.PublicKeySize || base64.RawStdEncoding.EncodeToString(key) != value {
		return nil, errInvalid
	}
	return ed25519.PublicKey(key), nil
}

func decodeSignature(value string) ([]byte, error) {
	sig, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil || len(sig) != ed25519.SignatureSize || base64.RawStdEncoding.EncodeToString(sig) != value {
		return nil, errInvalid
	}
	return sig, nil
}

func (s *Service) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/v1/session-key" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]string{
			"publicKey": base64.RawStdEncoding.EncodeToString(s.sessionKey.Public().(ed25519.PublicKey)),
		})
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errInvalid)
		return
	}
	if r.Body == nil {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	switch r.URL.Path {
	case "/v1/hosts/bootstrap":
		s.bootstrap(w, r)
	case "/v1/pairings":
		s.createInvitation(w, r)
	case "/v1/pairings/redeem":
		s.redeem(w, r)
	case "/v1/pairings/approve":
		s.transitionPairing(w, r, "approve", "approved")
	case "/v1/pairings/revoke":
		s.transitionPairing(w, r, "revoke", "revoked")
	case "/v1/pairings/status":
		s.pairingStatus(w, r)
	case "/v1/devices":
		s.listDevices(w, r)
	case "/v1/presence":
		s.heartbeat(w, r)
	case "/v1/sessions/challenge":
		s.createSessionChallenge(w, r)
	case "/v1/sessions/request":
		s.requestSession(w, r)
	case "/v1/sessions/pending":
		s.pendingSessions(w, r)
	case "/v1/sessions/active":
		s.activeHostSessions(w, r)
	case "/v1/sessions/decision":
		s.decideSession(w, r)
	case "/v1/sessions/status":
		s.sessionStatus(w, r)
	case "/v1/sessions/end":
		s.endSession(w, r)
	default:
		writeError(w, http.StatusNotFound, errNotFound)
	}
}

func readJSON(r *http.Request, target any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return errInvalid
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return errInvalid
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, errUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, errNotFound):
		return http.StatusNotFound
	case errors.Is(err, errConflict):
		return http.StatusConflict
	case errors.Is(err, errExpired):
		return http.StatusGone
	case errors.Is(err, errCapacity):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		writeError(w, status, errors.New("directory unavailable"))
		return
	}
	writeError(w, status, err)
}

func (s *Service) bootstrap(w http.ResponseWriter, r *http.Request) {
	provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	candidate := sha256.Sum256([]byte(provided))
	if subtle.ConstantTimeCompare(candidate[:], s.hostKeyHash[:]) != 1 || provided == "" {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	var req struct {
		PublicKey string `json:"publicKey"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	key, err := decodeKey(req.PublicKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	id := deviceID(key)
	signature, err := decodeSignature(req.Signature)
	if err != nil || !ed25519.Verify(key, SigningMessage("bootstrap-host", req.RequestID, id), signature) {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	err = s.update(func(d *state, now time.Time) error {
		if old, ok := d.Hosts[id]; ok {
			if old.PublicKey != req.PublicKey {
				return errConflict
			}
			return nil
		}
		if len(d.Hosts) >= maxHosts {
			return errCapacity
		}
		d.Hosts[id] = hostRecord{PublicKey: req.PublicKey, CreatedAt: now}
		return nil
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"hostId": id})
}

func (s *Service) createInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		Code      string `json:"code"`
		ExpiresAt int64  `json:"expiresAt"`
		Signature string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validID(req.HostID) || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	codeBytes, err := base64.RawURLEncoding.DecodeString(req.Code)
	if err != nil || len(codeBytes) != 24 || base64.RawURLEncoding.EncodeToString(codeBytes) != req.Code {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	codeHash := sha256.Sum256([]byte(req.Code))
	now := s.now().UTC()
	expires := time.Unix(req.ExpiresAt, 0).UTC()
	if !expires.After(now) || expires.After(now.Add(inviteLifetime)) {
		writeError(w, http.StatusBadRequest, errExpired)
		return
	}
	err = s.update(func(d *state, now time.Time) error {
		if !expires.After(now) {
			return errExpired
		}
		host, ok := d.Hosts[req.HostID]
		if !ok {
			return errNotFound
		}
		pub, _ := decodeKey(host.PublicKey)
		message := SigningMessage("create-invitation", req.HostID, req.RequestID, req.Code, fmt.Sprint(req.ExpiresAt))
		if !ed25519.Verify(pub, message, sig) {
			return errUnauthorized
		}
		if _, used := d.Requests[req.RequestID]; used {
			return errConflict
		}
		if _, exists := d.Invites[hex.EncodeToString(codeHash[:])]; exists {
			return errConflict
		}
		if len(d.Invites) >= maxInvites {
			return errCapacity
		}
		hostInvites := 0
		for _, invite := range d.Invites {
			if invite.HostID == req.HostID {
				hostInvites++
			}
		}
		if hostInvites >= maxInvitesPerHost {
			return errCapacity
		}
		recordRequest(d, req.RequestID, req.HostID, now)
		d.Invites[hex.EncodeToString(codeHash[:])] = invitation{HostID: req.HostID, CodeHash: hex.EncodeToString(codeHash[:]), RequestID: req.RequestID, ExpiresAt: expires, Signature: req.Signature}
		return nil
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"expiresAt": expires, "state": "waiting"})
}

func (s *Service) redeem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code            string `json:"code"`
		ClientPublicKey string `json:"clientPublicKey"`
		RequestID       string `json:"requestId"`
		Signature       string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	clientKey, err := decodeKey(req.ClientPublicKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	codeBytes, err := base64.RawURLEncoding.DecodeString(req.Code)
	if err != nil || len(codeBytes) != 24 || base64.RawURLEncoding.EncodeToString(codeBytes) != req.Code {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	clientID := deviceID(clientKey)
	if !ed25519.Verify(clientKey, SigningMessage("redeem-invitation", req.RequestID, req.Code, clientID), sig) {
		writeServiceError(w, errUnauthorized)
		return
	}
	codeHash := sha256.Sum256([]byte(req.Code))
	hash := hex.EncodeToString(codeHash[:])
	var result redeemResponse
	err = s.update(func(d *state, now time.Time) error {
		if prior, ok := d.Redeems[req.RequestID]; ok {
			if prior.CodeHash != hash || prior.ClientID != clientID {
				return errConflict
			}
			result = prior.Response
			return errNoStateChange
		}
		invite, ok := d.Invites[hash]
		if !ok {
			return errNotFound
		}
		if !invite.ExpiresAt.After(now) {
			delete(d.Invites, hash)
			return errExpired
		}
		if _, used := d.Requests[req.RequestID]; used {
			return errConflict
		}
		host, ok := d.Hosts[invite.HostID]
		if !ok {
			return errNotFound
		}
		count := 0
		for _, entry := range d.Pairings {
			if entry.HostID == invite.HostID {
				count++
			}
		}
		if len(d.Pairings) >= maxPairings || count >= maxPairingsHost {
			return errCapacity
		}
		pairBytes := make([]byte, 16)
		if _, err := rand.Read(pairBytes); err != nil {
			return err
		}
		pairID := hex.EncodeToString(pairBytes)
		d.Pairings[pairID] = pairing{ID: pairID, HostID: invite.HostID, ClientID: clientID, ClientKey: req.ClientPublicKey, State: "pending", CreatedAt: now, UpdatedAt: now}
		delete(d.Invites, hash)
		recordRequest(d, req.RequestID, invite.HostID, now)
		result = redeemResponse{
			PairID:                  pairID,
			HostID:                  invite.HostID,
			HostPublicKey:           host.PublicKey,
			HostInvitationRequestID: invite.RequestID,
			HostInvitationExpiresAt: invite.ExpiresAt,
			HostInvitationSignature: invite.Signature,
			ClientID:                clientID,
			State:                   "pending",
		}
		d.Redeems[req.RequestID] = redeemRecord{CodeHash: hash, ClientID: clientID, Response: result}
		return nil
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Service) transitionPairing(w http.ResponseWriter, r *http.Request, action, next string) {
	var req struct {
		HostID    string `json:"hostId"`
		PairID    string `json:"pairId"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validID(req.HostID) || !validRequestID(req.RequestID) || !validRequestID(req.PairID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err = s.update(func(d *state, now time.Time) error {
		entry, ok := d.Pairings[req.PairID]
		if !ok || entry.HostID != req.HostID {
			return errNotFound
		}
		host, ok := d.Hosts[req.HostID]
		if !ok {
			return errNotFound
		}
		pub, _ := decodeKey(host.PublicKey)
		if !ed25519.Verify(pub, SigningMessage("pairing-"+action, req.HostID, req.PairID, req.RequestID), sig) {
			return errUnauthorized
		}
		if _, used := d.Requests[req.RequestID]; used {
			return errConflict
		}
		if next == "approved" && entry.State != "pending" {
			return errConflict
		}
		if next == "revoked" && entry.State == "revoked" {
			return errConflict
		}
		entry.State, entry.UpdatedAt = next, now
		d.Pairings[req.PairID] = entry
		recordRequest(d, req.RequestID, req.HostID, now)
		return nil
	}, next == "revoked")
	if err != nil {
		writeServiceError(w, err)
		return
	}
	if next == "revoked" {
		s.invalidatePairingSessions(req.PairID)
	}
	writeJSON(w, http.StatusOK, map[string]string{"pairId": req.PairID, "state": next})
}

func (s *Service) pairingStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PairID    string `json:"pairId"`
		ClientID  string `json:"clientId"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validRequestID(req.PairID) || !validID(req.ClientID) || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	entry, ok := s.data.Pairings[req.PairID]
	if !ok || entry.ClientID != req.ClientID {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, errNotFound)
		return
	}
	if !ed25519.Verify(mustKey(entry.ClientKey), SigningMessage("pairing-status", req.PairID, req.ClientID, req.RequestID), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	host := s.data.Hosts[entry.HostID]
	presence := "offline"
	if !host.LastSeen.IsZero() && s.now().Sub(host.LastSeen) <= presenceTTL {
		presence = "online"
	}
	result := map[string]any{"pairId": entry.ID, "hostId": entry.HostID, "hostPublicKey": host.PublicKey, "state": entry.State, "presence": presence, "lastSeen": host.LastSeen}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, result)
}

func mustKey(encoded string) ed25519.PublicKey {
	key, _ := decodeKey(encoded)
	return key
}

func (s *Service) listDevices(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		Signature string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validID(req.HostID) || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	host, ok := s.data.Hosts[req.HostID]
	if !ok {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, errNotFound)
		return
	}
	if !ed25519.Verify(mustKey(host.PublicKey), SigningMessage("list-devices", req.HostID, req.RequestID), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	devices := make([]map[string]any, 0)
	for _, entry := range s.data.Pairings {
		if entry.HostID == req.HostID {
			devices = append(devices, map[string]any{"pairId": entry.ID, "clientId": entry.ClientID, "clientPublicKey": entry.ClientKey, "state": entry.State, "createdAt": entry.CreatedAt, "updatedAt": entry.UpdatedAt})
		}
	}
	presence := "offline"
	if !host.LastSeen.IsZero() && s.now().Sub(host.LastSeen) <= presenceTTL {
		presence = "online"
	}
	result := map[string]any{"hostId": req.HostID, "presence": presence, "lastSeen": host.LastSeen, "devices": devices}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, result)
}

func (s *Service) heartbeat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HostID    string `json:"hostId"`
		RequestID string `json:"requestId"`
		IssuedAt  int64  `json:"issuedAt"`
		Signature string `json:"signature"`
	}
	if readJSON(r, &req) != nil || !validID(req.HostID) || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := s.now().UTC()
	issuedAt := time.Unix(req.IssuedAt, 0).UTC()
	if issuedAt.Before(now.Add(-presenceTTL)) || issuedAt.After(now.Add(30*time.Second)) {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	err = s.update(func(d *state, now time.Time) error {
		host, ok := d.Hosts[req.HostID]
		if !ok {
			return errNotFound
		}
		pub, _ := decodeKey(host.PublicKey)
		if !ed25519.Verify(pub, SigningMessage("presence", req.HostID, req.RequestID, fmt.Sprint(req.IssuedAt)), sig) {
			return errUnauthorized
		}
		if _, used := d.Requests[req.RequestID]; used {
			return errConflict
		}
		recordRequest(d, req.RequestID, req.HostID, now)
		host.LastSeen = issuedAt
		d.Hosts[req.HostID] = host
		return nil
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hostId": req.HostID, "presence": "online", "lastSeen": issuedAt})
}

func (s *Service) update(change func(*state, time.Time) error, allowRevocationReserve ...bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	copy := cloneState(s.data)
	pruneState(&copy, now)
	if err := change(&copy, now); err != nil {
		if errors.Is(err, errNoStateChange) {
			return nil
		}
		return err
	}
	requestLimit := maxRequests - maxPairings
	requestHostLimit := maxRequestsPerHost - maxPairingsHost
	if len(allowRevocationReserve) > 0 && allowRevocationReserve[0] {
		requestLimit = maxRequests
		requestHostLimit = maxRequestsPerHost
	}
	if err := checkCapacity(copy, requestLimit, requestHostLimit, len(allowRevocationReserve) > 0 && allowRevocationReserve[0]); err != nil {
		return err
	}
	committed, err := s.save(copy)
	if committed {
		s.data = copy
	}
	if err != nil {
		return err
	}
	return nil
}

func pruneState(d *state, now time.Time) {
	for id, expiry := range d.Requests {
		if !expiry.After(now) {
			if _, hasRedeemResult := d.Redeems[id]; hasRedeemResult {
				continue
			}
			delete(d.Requests, id)
			delete(d.RequestHosts, id)
		}
	}
	for hash, invite := range d.Invites {
		if !invite.ExpiresAt.After(now) {
			delete(d.Invites, hash)
		}
	}
	for id, entry := range d.Pairings {
		if (entry.State == "revoked" || entry.State == "pending") && !entry.UpdatedAt.After(now.Add(-pairingRetention)) {
			delete(d.Pairings, id)
		}
	}
	for requestID, redeemed := range d.Redeems {
		if _, exists := d.Pairings[redeemed.Response.PairID]; !exists {
			delete(d.Redeems, requestID)
			if expiry, ok := d.Requests[requestID]; ok && !expiry.After(now) {
				delete(d.Requests, requestID)
				delete(d.RequestHosts, requestID)
			}
		}
	}
	pairedHosts := make(map[string]struct{}, len(d.Hosts))
	for _, entry := range d.Pairings {
		pairedHosts[entry.HostID] = struct{}{}
	}
	for id, host := range d.Hosts {
		if _, hasPairing := pairedHosts[id]; hasPairing {
			continue
		}
		lastActivity := host.CreatedAt
		if host.LastSeen.After(lastActivity) {
			lastActivity = host.LastSeen
		}
		if !lastActivity.After(now.Add(-hostRetention)) {
			delete(d.Hosts, id)
		}
	}
}

// checkCapacity gates replay storage. Other record quotas are checked only when
// adding a record, so rows created by an older version cannot prevent revocation.
func checkCapacity(d state, requestLimit, requestHostLimit int, allowRevocation bool) error {
	if len(d.RequestHosts) > len(d.Requests) {
		return errCapacity
	}
	legacyRequests := len(d.Requests) - len(d.RequestHosts)
	if allowRevocation {
		// Unattributed legacy IDs remain replay-protected, but cannot consume the
		// per-host reserve needed to revoke a pairing during a rolling upgrade.
		if len(d.RequestHosts) > requestLimit {
			return errCapacity
		}
	} else if len(d.Requests) > requestLimit || legacyRequests > requestHostLimit {
		return errCapacity
	}
	requestsByHost := make(map[string]int)
	for requestID, hostID := range d.RequestHosts {
		if _, exists := d.Requests[requestID]; !exists {
			return errCapacity
		}
		requestsByHost[hostID]++
		count := requestsByHost[hostID]
		if !allowRevocation {
			count += legacyRequests
		}
		if count > requestHostLimit {
			return errCapacity
		}
	}
	return nil
}

func cloneState(source state) state {
	d := emptyState()
	for id, value := range source.Hosts {
		d.Hosts[id] = value
	}
	for id, value := range source.Invites {
		d.Invites[id] = value
	}
	for id, value := range source.Pairings {
		d.Pairings[id] = value
	}
	for id, value := range source.Requests {
		d.Requests[id] = value
	}
	for id, value := range source.RequestHosts {
		d.RequestHosts[id] = value
	}
	for id, value := range source.Redeems {
		d.Redeems[id] = value
	}
	return d
}

func recordRequest(d *state, requestID, hostID string, now time.Time) {
	d.Requests[requestID] = now.Add(requestLifetime)
	d.RequestHosts[requestID] = hostID
}

func (s *Service) load() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		_, err := s.save(s.data)
		return err
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxStateBytes {
		return errors.New("directory state file is not a regular file or exceeds size limit")
	}
	file, err := os.Open(s.path)
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, maxStateBytes+1))
	decoder.DisallowUnknownFields()
	var loaded state
	if err := decoder.Decode(&loaded); err != nil {
		return fmt.Errorf("read directory state: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("directory state has trailing data")
	}
	if (loaded.Version != 1 && loaded.Version != stateVersion) || loaded.Hosts == nil || loaded.Invites == nil || loaded.Pairings == nil || loaded.Requests == nil {
		return errors.New("unsupported or invalid directory state")
	}
	loaded.Version = stateVersion
	if loaded.RequestHosts == nil {
		loaded.RequestHosts = map[string]string{}
	}
	if loaded.Redeems == nil {
		loaded.Redeems = map[string]redeemRecord{}
	}
	for id, host := range loaded.Hosts {
		key, err := decodeKey(host.PublicKey)
		if err != nil || deviceID(key) != id || host.CreatedAt.IsZero() {
			return errors.New("directory state contains invalid host identity")
		}
	}
	for hash, invite := range loaded.Invites {
		if !validID(hash) || invite.CodeHash != hash || !validID(invite.HostID) || !validRequestID(invite.RequestID) || invite.ExpiresAt.IsZero() || invite.Signature == "" {
			return errors.New("directory state contains invalid invitation")
		}
		if _, ok := loaded.Hosts[invite.HostID]; !ok {
			return errors.New("directory invitation references an unknown host")
		}
		if _, err := decodeSignature(invite.Signature); err != nil {
			return errors.New("directory state contains invalid invitation signature")
		}
	}
	for id, pair := range loaded.Pairings {
		if !validRequestID(id) || pair.ID != id || !validID(pair.HostID) || !validID(pair.ClientID) || (pair.State != "pending" && pair.State != "approved" && pair.State != "revoked") || pair.CreatedAt.IsZero() || pair.UpdatedAt.IsZero() {
			return errors.New("directory state contains invalid pairing")
		}
		if _, ok := loaded.Hosts[pair.HostID]; !ok {
			return errors.New("directory pairing references an unknown host")
		}
		key, err := decodeKey(pair.ClientKey)
		if err != nil || deviceID(key) != pair.ClientID {
			return errors.New("directory state contains invalid client identity")
		}
	}
	for id, expiry := range loaded.Requests {
		if !validRequestID(id) || expiry.IsZero() {
			return errors.New("directory state contains invalid request replay entry")
		}
	}
	for id, hostID := range loaded.RequestHosts {
		if !validRequestID(id) || !validID(hostID) {
			return errors.New("directory state contains invalid request owner")
		}
		if _, exists := loaded.Requests[id]; !exists {
			return errors.New("directory request owner references an unknown request")
		}
	}
	for requestID, redeemed := range loaded.Redeems {
		if !validRequestID(requestID) || !validID(redeemed.CodeHash) || !validID(redeemed.ClientID) ||
			!validRequestID(redeemed.Response.PairID) || !validID(redeemed.Response.HostID) ||
			!validRequestID(redeemed.Response.HostInvitationRequestID) || redeemed.Response.ClientID != redeemed.ClientID ||
			redeemed.Response.State != "pending" || redeemed.Response.HostInvitationExpiresAt.IsZero() {
			return errors.New("directory state contains invalid redemption replay entry")
		}
		hostKey, err := decodeKey(redeemed.Response.HostPublicKey)
		if err != nil || deviceID(hostKey) != redeemed.Response.HostID {
			return errors.New("directory state contains invalid redemption host identity")
		}
		if _, err := decodeSignature(redeemed.Response.HostInvitationSignature); err != nil {
			return errors.New("directory state contains invalid redemption signature")
		}
		pair, ok := loaded.Pairings[redeemed.Response.PairID]
		if !ok || pair.HostID != redeemed.Response.HostID || pair.ClientID != redeemed.ClientID {
			return errors.New("directory redemption references an unknown pairing")
		}
		host, ok := loaded.Hosts[redeemed.Response.HostID]
		if !ok || host.PublicKey != redeemed.Response.HostPublicKey {
			return errors.New("directory redemption references an unknown host")
		}
	}
	s.data = loaded
	if err := os.Chmod(s.path, 0o600); err != nil {
		return err
	}
	return nil
}

func (s *Service) save(value state) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return false, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	if len(data) > maxStateBytes {
		return false, errors.New("directory state exceeds size limit")
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".directory-*.tmp")
	if err != nil {
		return false, err
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(0o600); err != nil {
		temp.Close()
		return false, err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return false, err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return false, err
	}
	if err := temp.Close(); err != nil {
		return false, err
	}
	return replaceFile(name, s.path)
}
