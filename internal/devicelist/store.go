// Package devicelist stores the user's public metadata for paired host devices.
// It never stores a device private key, relay bearer, or session token.
package devicelist

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxFileBytes = 1 << 20

var (
	ErrInvalidPath   = errors.New("paired device list path is required")
	ErrInvalidDevice = errors.New("paired device record is invalid")
	ErrInvalidFile   = errors.New("paired device list file is invalid")
	ErrCapacity      = errors.New("paired device list capacity reached")
)

// Device contains only local display metadata and the host public identity.
// Pair status and presence are fetched from the directory when needed.
type Device struct {
	PairID        string    `json:"pairId"`
	HostID        string    `json:"hostId"`
	HostPublicKey []byte    `json:"hostPublicKey"`
	DirectoryURL  string    `json:"directoryUrl"`
	DisplayName   string    `json:"displayName"`
	AddedAt       time.Time `json:"addedAt"`
}

type fileState struct {
	Version int      `json:"version"`
	Devices []Device `json:"devices"`
}

// Store persists a per-user list of paired host devices.
type Store struct {
	mu   sync.Mutex
	path string
}

// Open creates a store handle for path. The file itself is created on the
// first update; a missing file represents an empty list.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, ErrInvalidPath
	}
	return &Store{path: filepath.Clean(path)}, nil
}

// List returns the current device records sorted by their addition time.
func (s *Store) List() ([]Device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.read()
	if err != nil {
		return nil, err
	}
	result := make([]Device, len(state.Devices))
	for index, device := range state.Devices {
		result[index] = cloneDevice(device)
	}
	sort.SliceStable(result, func(left, right int) bool {
		if result[left].AddedAt.Equal(result[right].AddedAt) {
			return result[left].PairID < result[right].PairID
		}
		return result[left].AddedAt.Before(result[right].AddedAt)
	})
	return result, nil
}

// Upsert adds a host record or updates the existing entry with the same pair ID.
func (s *Store) Upsert(device Device) error {
	if err := validateDevice(device); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.read()
	if err != nil {
		return err
	}
	replaced := false
	for index := range state.Devices {
		if state.Devices[index].PairID == device.PairID {
			state.Devices[index] = cloneDevice(device)
			replaced = true
			break
		}
	}
	if !replaced {
		state.Devices = append(state.Devices, cloneDevice(device))
	}
	return s.write(state)
}

// Remove deletes a paired host by pair ID. Removing an unknown ID succeeds.
func (s *Store) Remove(pairID string) error {
	if !validHex(pairID, 16) {
		return ErrInvalidDevice
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.read()
	if err != nil {
		return err
	}
	devices := state.Devices[:0]
	for _, device := range state.Devices {
		if device.PairID != pairID {
			devices = append(devices, device)
		}
	}
	state.Devices = devices
	return s.write(state)
}

func (s *Store) read() (fileState, error) {
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return fileState{Version: 1, Devices: []Device{}}, nil
	}
	if err != nil {
		return fileState{}, fmt.Errorf("read paired device list: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fileState{}, fmt.Errorf("inspect paired device list: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return fileState{}, ErrInvalidFile
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil {
		return fileState{}, fmt.Errorf("read paired device list: %w", err)
	}
	if len(data) > maxFileBytes {
		return fileState{}, ErrInvalidFile
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var state fileState
	if err := decoder.Decode(&state); err != nil {
		return fileState{}, fmt.Errorf("%w: %v", ErrInvalidFile, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF || state.Version != 1 || state.Devices == nil {
		return fileState{}, ErrInvalidFile
	}
	seen := make(map[string]struct{}, len(state.Devices))
	for _, device := range state.Devices {
		if err := validateDevice(device); err != nil {
			return fileState{}, ErrInvalidFile
		}
		if _, exists := seen[device.PairID]; exists {
			return fileState{}, ErrInvalidFile
		}
		seen[device.PairID] = struct{}{}
	}
	return state, nil
}

func (s *Store) write(state fileState) (resultErr error) {
	data, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("encode paired device list: %w", err)
	}
	if len(data)+1 > maxFileBytes {
		return ErrCapacity
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create paired device list directory: %w", err)
	}
	file, err := os.CreateTemp(filepath.Dir(s.path), ".devices-*.tmp")
	if err != nil {
		return fmt.Errorf("create paired device list temporary file: %w", err)
	}
	tempPath := file.Name()
	defer func() {
		_ = os.Remove(tempPath)
	}()
	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return fmt.Errorf("set paired device list permissions: %w", err)
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return fmt.Errorf("encode paired device list: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync paired device list: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close paired device list: %w", err)
	}
	if err := replaceFile(tempPath, s.path); err != nil {
		return fmt.Errorf("replace paired device list: %w", err)
	}
	if err := syncDirectory(filepath.Dir(s.path)); err != nil {
		return fmt.Errorf("sync paired device list directory: %w", err)
	}
	return nil
}

func validateDevice(device Device) error {
	if !validHex(device.PairID, 16) || !validHex(device.HostID, sha256.Size) ||
		len(device.HostPublicKey) != ed25519.PublicKeySize || identityID(device.HostPublicKey) != device.HostID ||
		!validDirectoryURL(device.DirectoryURL) ||
		len(device.DisplayName) == 0 || len(device.DisplayName) > 128 || strings.TrimSpace(device.DisplayName) != device.DisplayName ||
		device.AddedAt.IsZero() {
		return ErrInvalidDevice
	}
	return nil
}

func validDirectoryURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.RawQuery != "" ||
		parsed.Fragment != "" || parsed.Hostname() == "" || strings.ContainsAny(raw, "\r\n") {
		return false
	}
	switch parsed.Scheme {
	case "https":
		return true
	case "http":
		host := parsed.Hostname()
		ip := net.ParseIP(host)
		return host == "localhost" || ip != nil && ip.IsLoopback()
	default:
		return false
	}
}

func cloneDevice(device Device) Device {
	device.HostPublicKey = append([]byte(nil), device.HostPublicKey...)
	return device
}

func identityID(key []byte) string {
	digest := sha256.Sum256(key)
	return hex.EncodeToString(digest[:])
}

func validHex(value string, byteLength int) bool {
	if len(value) != byteLength*2 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
