package directory

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/sessionauth"
)

const (
	sessionRequestLifetime = 2 * time.Minute
	hostChallengeLifetime  = 45 * time.Second
	sessionRecordLifetime  = 30 * time.Minute
	maxSessionChallenges   = 1024
	maxSessionRecords      = 4096
	maxSessionRequestIDs   = 16384
)

type sessionChallenge struct {
	PairID      string
	ClientID    string
	HostID      string
	ClientNonce string
	ServerNonce string
	ExpiresAt   time.Time
}

type sessionRecord struct {
	SessionID           string
	PairID              string
	ClientID            string
	HostID              string
	ClientNonce         string
	ServerNonce         string
	HostNonce           string
	CreatedAt           time.Time
	ExpiresAt           time.Time
	State               string
	HostChallenge       sessionauth.ApprovalChallenge
	DecisionRequestID   string
	Decision            string
	HostAuthorization   string
	ClientAuthorization string
}

type sessionChallengeRequest struct {
	PairID      string `json:"pairId"`
	ClientID    string `json:"clientId"`
	ClientNonce string `json:"clientNonce"`
	RequestID   string `json:"requestId"`
	IssuedAt    int64  `json:"issuedAt"`
	Signature   string `json:"signature"`
}

type sessionRequest struct {
	SessionID   string `json:"sessionId"`
	PairID      string `json:"pairId"`
	ClientID    string `json:"clientId"`
	HostID      string `json:"hostId"`
	ClientNonce string `json:"clientNonce"`
	ServerNonce string `json:"serverNonce"`
	ExpiresAt   int64  `json:"expiresAt"`
	RequestID   string `json:"requestId"`
	Signature   string `json:"signature"`
}

type hostSessionListRequest struct {
	HostID    string `json:"hostId"`
	RequestID string `json:"requestId"`
	IssuedAt  int64  `json:"issuedAt"`
	Signature string `json:"signature"`
}

type activeHostSession struct {
	SessionID     string `json:"sessionId"`
	PairID        string `json:"pairId"`
	ClientID      string `json:"clientId"`
	ExpiresAt     int64  `json:"expiresAt"`
	Authorization string `json:"authorization"`
}

type sessionDecisionRequest struct {
	RequestID     string                        `json:"requestId"`
	Decision      string                        `json:"decision"`
	Challenge     sessionauth.ApprovalChallenge `json:"challenge"`
	HostSignature string                        `json:"hostSignature"`
}

type sessionStatusRequest struct {
	SessionID string `json:"sessionId"`
	PairID    string `json:"pairId"`
	ClientID  string `json:"clientId"`
	RequestID string `json:"requestId"`
	IssuedAt  int64  `json:"issuedAt"`
	Signature string `json:"signature"`
}

type endSessionRequest struct {
	SessionID string `json:"sessionId"`
	PairID    string `json:"pairId"`
	ActorID   string `json:"actorId"`
	ActorRole string `json:"actorRole"`
	RequestID string `json:"requestId"`
	IssuedAt  int64  `json:"issuedAt"`
	Signature string `json:"signature"`
}

func (s *Service) createSessionChallenge(w http.ResponseWriter, r *http.Request) {
	var req sessionChallengeRequest
	if readJSON(r, &req) != nil || !validRequestID(req.PairID) || !validID(req.ClientID) ||
		!validID(req.ClientNonce) || !validRequestID(req.RequestID) || !recentRequestTime(s.now(), req.IssuedAt) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	pair, ok := s.data.Pairings[req.PairID]
	if !ok || pair.ClientID != req.ClientID {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, errNotFound)
		return
	}
	clientKey, keyErr := decodeKey(pair.ClientKey)
	if pair.State != "approved" || keyErr != nil || !ed25519.Verify(clientKey,
		SigningMessage("session-challenge", req.PairID, req.ClientID, req.ClientNonce, req.RequestID, fmt.Sprint(req.IssuedAt)), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	if !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	if s.hostHasActiveSessionLocked(pair.HostID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	if len(s.sessionChallenges) >= maxSessionChallenges {
		s.mu.Unlock()
		writeError(w, http.StatusServiceUnavailable, errCapacity)
		return
	}
	sessionID, err := randomHex(16)
	if err != nil {
		s.mu.Unlock()
		writeServiceError(w, err)
		return
	}
	serverNonce, err := randomHex(32)
	if err != nil {
		s.mu.Unlock()
		writeServiceError(w, err)
		return
	}
	expires := now.Add(sessionRequestLifetime)
	s.sessionChallenges[sessionID] = sessionChallenge{
		PairID: req.PairID, ClientID: req.ClientID, HostID: pair.HostID,
		ClientNonce: req.ClientNonce, ServerNonce: serverNonce, ExpiresAt: expires,
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{
		"sessionId": sessionID, "pairId": req.PairID, "clientId": req.ClientID,
		"hostId": pair.HostID, "clientNonce": req.ClientNonce, "serverNonce": serverNonce,
		"expiresAt": expires.Unix(), "state": "challenge",
	})
}

func (s *Service) requestSession(w http.ResponseWriter, r *http.Request) {
	var req sessionRequest
	if readJSON(r, &req) != nil || !validRequestID(req.SessionID) || !validRequestID(req.PairID) ||
		!validID(req.ClientID) || !validID(req.HostID) || !validID(req.ClientNonce) ||
		!validID(req.ServerNonce) || !validRequestID(req.RequestID) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	expires := time.Unix(req.ExpiresAt, 0).UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	challenge, ok := s.sessionChallenges[req.SessionID]
	if !ok {
		s.mu.Unlock()
		writeError(w, http.StatusGone, errExpired)
		return
	}
	if !expires.After(now) || expires.After(challenge.ExpiresAt) || challenge.PairID != req.PairID ||
		challenge.ClientID != req.ClientID || challenge.HostID != req.HostID ||
		challenge.ClientNonce != req.ClientNonce || challenge.ServerNonce != req.ServerNonce {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	pair, ok := s.data.Pairings[req.PairID]
	if !ok || pair.State != "approved" || pair.HostID != req.HostID || pair.ClientID != req.ClientID {
		delete(s.sessionChallenges, req.SessionID)
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	clientKey, keyErr := decodeKey(pair.ClientKey)
	if keyErr != nil || !ed25519.Verify(clientKey, SigningMessage(
		"session-request", req.SessionID, req.ClientID, req.HostID, req.PairID,
		req.ClientNonce, req.ServerNonce, fmt.Sprint(req.ExpiresAt), req.RequestID,
	), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	if s.hostHasActiveSessionLocked(req.HostID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	if len(s.sessions) >= maxSessionRecords {
		s.mu.Unlock()
		writeError(w, http.StatusServiceUnavailable, errCapacity)
		return
	}
	if !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	delete(s.sessionChallenges, req.SessionID)
	s.sessions[req.SessionID] = &sessionRecord{
		SessionID: req.SessionID, PairID: req.PairID, ClientID: req.ClientID, HostID: req.HostID,
		ClientNonce: req.ClientNonce, ServerNonce: req.ServerNonce, CreatedAt: now,
		ExpiresAt: expires, State: "pending",
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{
		"sessionId": req.SessionID, "pairId": req.PairID, "state": "pending", "expiresAt": expires.Unix(),
	})
}

func (s *Service) pendingSessions(w http.ResponseWriter, r *http.Request) {
	var req hostSessionListRequest
	if readJSON(r, &req) != nil || !validID(req.HostID) || !validRequestID(req.RequestID) || !recentRequestTime(s.now(), req.IssuedAt) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	host, ok := s.data.Hosts[req.HostID]
	if !ok || !ed25519.Verify(mustKey(host.PublicKey), SigningMessage(
		"session-pending", req.HostID, req.RequestID, fmt.Sprint(req.IssuedAt),
	), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	if !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	ids := make([]string, 0)
	for id, item := range s.sessions {
		if item.HostID == req.HostID && item.State == "pending" && item.ExpiresAt.After(now) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	result := make([]sessionauth.ApprovalChallenge, 0, len(ids))
	for _, id := range ids {
		item := s.sessions[id]
		if item.HostNonce != "" && item.HostChallenge.ExpiresAt > now.Unix() {
			result = append(result, item.HostChallenge)
			continue
		}
		hostNonce, err := randomHex(32)
		if err != nil {
			s.mu.Unlock()
			writeServiceError(w, err)
			return
		}
		challengeExpires := minTime(item.ExpiresAt, now.Add(hostChallengeLifetime))
		challenge := sessionauth.ApprovalChallenge{
			SessionID: item.SessionID, ClientID: item.ClientID, HostID: item.HostID, PairID: item.PairID,
			ClientNonce: item.ClientNonce, ServerNonce: item.ServerNonce, HostNonce: hostNonce,
			State: "pending", ExpiresAt: challengeExpires.Unix(),
		}
		challenge, err = sessionauth.SignApprovalChallenge(s.sessionKey, challenge)
		if err != nil {
			s.mu.Unlock()
			writeServiceError(w, err)
			return
		}
		item.HostNonce = hostNonce
		item.HostChallenge = challenge
		result = append(result, challenge)
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"hostId": req.HostID, "sessions": result})
}

// activeHostSessions lets a restarted host recover its still-valid session grant
// and lets it explicitly end an orphaned session after a transient network error.
func (s *Service) activeHostSessions(w http.ResponseWriter, r *http.Request) {
	var req hostSessionListRequest
	if readJSON(r, &req) != nil || !validID(req.HostID) || !validRequestID(req.RequestID) || !recentRequestTime(s.now(), req.IssuedAt) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	host, ok := s.data.Hosts[req.HostID]
	if !ok || !ed25519.Verify(mustKey(host.PublicKey), SigningMessage(
		"session-active", req.HostID, req.RequestID, fmt.Sprint(req.IssuedAt),
	), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	if !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	ids := make([]string, 0)
	for id, item := range s.sessions {
		pair, exists := s.data.Pairings[item.PairID]
		if item.HostID == req.HostID && item.State == "approved" && item.ExpiresAt.After(now) &&
			exists && pair.HostID == req.HostID && pair.ClientID == item.ClientID &&
			pair.State == "approved" && item.HostAuthorization != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	result := make([]activeHostSession, 0, len(ids))
	for _, id := range ids {
		item := s.sessions[id]
		result = append(result, activeHostSession{
			SessionID: item.SessionID, PairID: item.PairID, ClientID: item.ClientID,
			ExpiresAt: item.ExpiresAt.Unix(), Authorization: item.HostAuthorization,
		})
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"hostId": req.HostID, "sessions": result})
}

func (s *Service) decideSession(w http.ResponseWriter, r *http.Request) {
	var req sessionDecisionRequest
	if readJSON(r, &req) != nil || !validRequestID(req.RequestID) ||
		(req.Decision != "approve" && req.Decision != "deny") {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	challenge := req.Challenge
	hostSig, err := decodeSignature(req.HostSignature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	item, ok := s.sessions[challenge.SessionID]
	if !ok || (item.State != "pending" && item.State != "approved" && item.State != "denied") ||
		((item.State == "pending" || item.State == "approved") && !item.ExpiresAt.After(now)) ||
		item.PairID != challenge.PairID || item.ClientID != challenge.ClientID || item.HostID != challenge.HostID ||
		item.ClientNonce != challenge.ClientNonce || item.ServerNonce != challenge.ServerNonce ||
		item.HostNonce != challenge.HostNonce || item.HostChallenge != challenge {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	var challengeErr error
	if item.State == "pending" {
		challengeErr = sessionauth.VerifyApprovalChallenge(s.sessionKey.Public().(ed25519.PublicKey), challenge, now)
	} else {
		challengeErr = sessionauth.VerifyApprovalChallengeSignature(s.sessionKey.Public().(ed25519.PublicKey), challenge)
	}
	if challengeErr != nil {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	pair, ok := s.data.Pairings[item.PairID]
	if !ok || pair.State != "approved" || pair.HostID != item.HostID || pair.ClientID != item.ClientID {
		item.State = "revoked"
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	host, ok := s.data.Hosts[item.HostID]
	if !ok || !ed25519.Verify(mustKey(host.PublicKey), sessionauth.DecisionMessage(challenge, req.Decision), hostSig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	if item.State != "pending" {
		if item.DecisionRequestID != req.RequestID || item.Decision != req.Decision {
			s.mu.Unlock()
			writeError(w, http.StatusConflict, errConflict)
			return
		}
		response := map[string]any{"sessionId": item.SessionID, "state": item.State}
		if item.State == "approved" {
			response["expiresAt"] = item.ExpiresAt.Unix()
			response["authorization"] = item.HostAuthorization
		}
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, response)
		return
	}
	if !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	item.DecisionRequestID = req.RequestID
	item.Decision = req.Decision
	if req.Decision == "deny" {
		item.State = "denied"
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"sessionId": item.SessionID, "state": "denied"})
		return
	}
	issuedAt := now.Unix()
	expires := now.Add(sessionauth.TokenLifetime)
	claims := sessionauth.Claims{
		Version: 1, SessionID: item.SessionID, ClientID: item.ClientID, HostID: item.HostID,
		PairID: item.PairID, ClientNonce: item.ClientNonce, ServerNonce: item.ServerNonce,
		HostNonce: challenge.HostNonce, Approval: "approved", IssuedAt: issuedAt, ExpiresAt: expires.Unix(),
	}
	claims.Audience = "host"
	item.HostAuthorization, err = sessionauth.Sign(s.sessionKey, claims)
	if err == nil {
		claims.Audience = "viewer"
		item.ClientAuthorization, err = sessionauth.Sign(s.sessionKey, claims)
	}
	if err != nil {
		item.State = "failed"
		s.mu.Unlock()
		writeServiceError(w, err)
		return
	}
	item.State, item.ExpiresAt = "approved", expires
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": item.SessionID, "state": "approved", "expiresAt": expires.Unix(),
		"authorization": item.HostAuthorization,
	})
}

func (s *Service) sessionStatus(w http.ResponseWriter, r *http.Request) {
	var req sessionStatusRequest
	if readJSON(r, &req) != nil || !validRequestID(req.SessionID) || !validRequestID(req.PairID) ||
		!validID(req.ClientID) || !validRequestID(req.RequestID) || !recentRequestTime(s.now(), req.IssuedAt) {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	item, ok := s.sessions[req.SessionID]
	if !ok || item.PairID != req.PairID || item.ClientID != req.ClientID {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, errNotFound)
		return
	}
	pair, ok := s.data.Pairings[item.PairID]
	if !ok || pair.ClientID != req.ClientID || !ed25519.Verify(mustKey(pair.ClientKey), SigningMessage(
		"session-status", req.SessionID, req.PairID, req.ClientID, req.RequestID, fmt.Sprint(req.IssuedAt),
	), sig) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	if !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, errConflict)
		return
	}
	state := item.State
	if pair.State != "approved" && state == "approved" {
		state = "revoked"
	}
	if state == "approved" && !item.ExpiresAt.After(now) {
		state = "expired"
	}
	response := map[string]any{"sessionId": item.SessionID, "pairId": item.PairID, "state": state, "expiresAt": item.ExpiresAt.Unix()}
	if state == "approved" {
		response["authorization"] = item.ClientAuthorization
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, response)
}

func (s *Service) endSession(w http.ResponseWriter, r *http.Request) {
	var req endSessionRequest
	if readJSON(r, &req) != nil || !validRequestID(req.SessionID) || !validRequestID(req.PairID) ||
		!validID(req.ActorID) || !validRequestID(req.RequestID) || !recentRequestTime(s.now(), req.IssuedAt) ||
		(req.ActorRole != "host" && req.ActorRole != "viewer") {
		writeError(w, http.StatusBadRequest, errInvalid)
		return
	}
	sig, err := decodeSignature(req.Signature)
	if err != nil {
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	now := s.now().UTC()
	s.mu.Lock()
	s.sweepSessionsLocked(now)
	item, ok := s.sessions[req.SessionID]
	if !ok || item.PairID != req.PairID {
		s.mu.Unlock()
		writeError(w, http.StatusNotFound, errNotFound)
		return
	}
	pair, ok := s.data.Pairings[item.PairID]
	if !ok || pair.State != "approved" {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	var expectedID string
	var publicKey ed25519.PublicKey
	if req.ActorRole == "host" {
		expectedID = item.HostID
		if host, exists := s.data.Hosts[item.HostID]; exists {
			publicKey = mustKey(host.PublicKey)
		}
	} else {
		expectedID = item.ClientID
		publicKey = mustKey(pair.ClientKey)
	}
	if req.ActorID != expectedID || len(publicKey) != ed25519.PublicKeySize || !ed25519.Verify(publicKey, SigningMessage(
		"session-end", req.SessionID, req.PairID, req.ActorRole, req.ActorID, req.RequestID, fmt.Sprint(req.IssuedAt),
	), sig) || !s.consumeSessionRequestLocked(req.RequestID, now) {
		s.mu.Unlock()
		writeError(w, http.StatusUnauthorized, errUnauthorized)
		return
	}
	item.State = "ended"
	item.HostAuthorization, item.ClientAuthorization = "", ""
	invalidator := s.sessionInvalidator
	s.mu.Unlock()
	if invalidator != nil {
		invalidator(req.SessionID)
	}
	writeJSON(w, http.StatusOK, map[string]string{"sessionId": req.SessionID, "state": "ended"})
}

func (s *Service) SetSessionInvalidator(invalidator func(string)) {
	s.mu.Lock()
	s.sessionInvalidator = invalidator
	s.mu.Unlock()
}

func (s *Service) SessionPublicKey() ed25519.PublicKey {
	return append(ed25519.PublicKey(nil), s.sessionKey.Public().(ed25519.PublicKey)...)
}

// SessionActive is called by the signaling server when a native peer presents
// a grant. Pending approval and grants from revoked or ended pairings are never active.
func (s *Service) SessionActive(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	s.sweepSessionsLocked(now)
	item, ok := s.sessions[sessionID]
	if !ok || item.State != "approved" || !item.ExpiresAt.After(now) {
		return false
	}
	pair, ok := s.data.Pairings[item.PairID]
	return ok && pair.State == "approved"
}

func (s *Service) invalidatePairingSessions(pairID string) {
	s.mu.Lock()
	ids := make([]string, 0)
	for id, item := range s.sessions {
		if item.PairID == pairID && (item.State == "pending" || item.State == "approved") {
			item.State = "revoked"
			item.HostAuthorization, item.ClientAuthorization = "", ""
			ids = append(ids, id)
		}
	}
	invalidator := s.sessionInvalidator
	s.mu.Unlock()
	if invalidator != nil {
		for _, id := range ids {
			invalidator(id)
		}
	}
}

func (s *Service) sweepSessionsLocked(now time.Time) {
	for id, item := range s.sessionChallenges {
		if !item.ExpiresAt.After(now) {
			delete(s.sessionChallenges, id)
		}
	}
	for id, item := range s.sessions {
		if item.State == "pending" && !item.ExpiresAt.After(now) {
			item.State = "expired"
			item.HostNonce = ""
			item.HostChallenge = sessionauth.ApprovalChallenge{}
			item.HostAuthorization, item.ClientAuthorization = "", ""
		}
		if item.State == "approved" && !item.ExpiresAt.After(now) {
			item.State = "expired"
			item.HostNonce = ""
			item.HostChallenge = sessionauth.ApprovalChallenge{}
			item.HostAuthorization, item.ClientAuthorization = "", ""
		}
		if item.State != "approved" && item.State != "pending" && item.CreatedAt.Add(sessionRecordLifetime).Before(now) {
			delete(s.sessions, id)
		}
	}
	for id, expiry := range s.seenSessionRequests {
		if !expiry.After(now) {
			delete(s.seenSessionRequests, id)
		}
	}
}

func (s *Service) hostHasActiveSessionLocked(hostID string, now time.Time) bool {
	for _, item := range s.sessions {
		if item.HostID == hostID && (item.State == "pending" || (item.State == "approved" && item.ExpiresAt.After(now))) {
			return true
		}
	}
	return false
}

func (s *Service) consumeSessionRequestLocked(requestID string, now time.Time) bool {
	if !validRequestID(requestID) {
		return false
	}
	if expiry, exists := s.seenSessionRequests[requestID]; exists && expiry.After(now) {
		return false
	}
	if len(s.seenSessionRequests) >= maxSessionRequestIDs {
		for id, expiry := range s.seenSessionRequests {
			if !expiry.After(now) {
				delete(s.seenSessionRequests, id)
			}
		}
		if len(s.seenSessionRequests) >= maxSessionRequestIDs {
			return false
		}
	}
	s.seenSessionRequests[requestID] = now.Add(requestLifetime)
	return true
}

func recentRequestTime(now time.Time, issuedAt int64) bool {
	issued := time.Unix(issuedAt, 0)
	return !issued.Before(now.Add(-presenceTTL)) && !issued.After(now.Add(30*time.Second))
}

func randomHex(bytes int) (string, error) {
	value := make([]byte, bytes)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
