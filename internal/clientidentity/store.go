package clientidentity

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

var ErrUnsupported = errors.New("client identity storage is not supported on this platform")

const (
	defaultService = "io.aerodesk.client-device-identity"
	defaultAccount = "ed25519.v1"
)

// Store persists one native client identity using the current platform's user store.
type Store struct {
	service string
	account string
}

// NewStore returns the client identity store for the current platform and user.
func NewStore() *Store {
	return newStore(defaultService, defaultAccount)
}

func newStore(service, account string) *Store {
	return &Store{service: service, account: account}
}

func (s *Store) targetName() string {
	digest := sha256.Sum256([]byte(s.service + "\x00" + s.account))
	return "AeroDesk.ClientIdentity.v1." + hex.EncodeToString(digest[:])
}
