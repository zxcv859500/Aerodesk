// Package clientidentity provides the Ed25519 identity format used by native clients.
package clientidentity

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
)

var ErrInvalidSeed = errors.New("client identity seed must be 32 bytes")

// Identity keeps the signing key private and exposes only the public identity and signer.
type Identity struct {
	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
	deviceID   string
}

func identityFromSeed(seed []byte) (*Identity, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, ErrInvalidSeed
	}

	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)
	digest := sha256.Sum256(publicKey)
	return &Identity{
		privateKey: privateKey,
		publicKey:  publicKey,
		deviceID:   hex.EncodeToString(digest[:]),
	}, nil
}

// PublicKey returns the 32-byte Ed25519 public key.
func (i *Identity) PublicKey() []byte {
	if i == nil {
		return nil
	}
	return append([]byte(nil), i.publicKey...)
}

// DeviceID returns SHA-256(publicKey) as lowercase hexadecimal.
func (i *Identity) DeviceID() string {
	if i == nil {
		return ""
	}
	return i.deviceID
}

// Sign signs the directory API's canonical message bytes.
func (i *Identity) Sign(message []byte) []byte {
	if i == nil {
		return nil
	}
	return ed25519.Sign(i.privateKey, message)
}
