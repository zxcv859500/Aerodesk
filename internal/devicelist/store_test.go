package devicelist

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func testDevice(t *testing.T, pairByte byte, name string) Device {
	t.Helper()
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(publicKey)
	return Device{
		PairID:        strings.Repeat(hex.EncodeToString([]byte{pairByte}), 16),
		HostID:        hex.EncodeToString(hash[:]),
		HostPublicKey: publicKey,
		DirectoryURL:  "https://relay.example/api/directory",
		DisplayName:   name,
		AddedAt:       time.Now().UTC().Truncate(time.Second),
	}
}

func TestStoreUpsertListAndRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "AeroDesk", "devices.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	devices, err := store.List()
	if err != nil || len(devices) != 0 {
		t.Fatalf("empty list = %+v, %v", devices, err)
	}

	device := testDevice(t, 0x2a, "Office Mac")
	if err := store.Upsert(device); err != nil {
		t.Fatal(err)
	}
	device.DisplayName = "Updated Mac"
	if err := store.Upsert(device); err != nil {
		t.Fatal(err)
	}
	devices, err = store.List()
	if err != nil || len(devices) != 1 || devices[0].DisplayName != "Updated Mac" {
		t.Fatalf("upserted list = %+v, %v", devices, err)
	}

	originalFirstByte := devices[0].HostPublicKey[0]
	devices[0].HostPublicKey[0] ^= 0xff
	devices, err = store.List()
	if err != nil || devices[0].HostPublicKey[0] != originalFirstByte {
		t.Fatalf("List exposed mutable key bytes: %+v, %v", devices, err)
	}

	if err := store.Remove(device.PairID); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(device.PairID); err != nil {
		t.Fatalf("removing missing pair should be idempotent: %v", err)
	}
	devices, err = store.List()
	if err != nil || len(devices) != 0 {
		t.Fatalf("removed list = %+v, %v", devices, err)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("device list permissions = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestStoreRejectsInvalidRecordsAndCorruptFiles(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	invalid := testDevice(t, 0x21, "Invalid")
	invalid.HostID = strings.Repeat("0", 64)
	if err := store.Upsert(invalid); !errors.Is(err, ErrInvalidDevice) {
		t.Fatalf("mismatched host identity error = %v", err)
	}
	invalid = testDevice(t, 0x22, "Invalid URL")
	invalid.DirectoryURL = "http://directory.example/api/directory"
	if err := store.Upsert(invalid); !errors.Is(err, ErrInvalidDevice) {
		t.Fatalf("non-loopback HTTP URL error = %v", err)
	}
	invalid = testDevice(t, 0x23, "Invalid name")
	invalid.DisplayName = " padded "
	if err := store.Upsert(invalid); !errors.Is(err, ErrInvalidDevice) {
		t.Fatalf("invalid display name error = %v", err)
	}

	if err := os.WriteFile(store.path, []byte(`{"version":1,"devices":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.List(); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("corrupt file error = %v", err)
	}
	if err := os.WriteFile(store.path, make([]byte, maxFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.List(); !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("oversized file error = %v", err)
	}
}

func TestStoreSerializesConcurrentUpdates(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	const count = 12
	var wait sync.WaitGroup
	for index := 0; index < count; index++ {
		device := testDevice(t, byte(index+1), "Device "+string(rune('A'+index)))
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := store.Upsert(device); err != nil {
				t.Errorf("upsert device: %v", err)
			}
		}()
	}
	wait.Wait()
	devices, err := store.List()
	if err != nil || len(devices) != count {
		t.Fatalf("concurrent list has %d records, err %v; want %d", len(devices), err, count)
	}
}

func TestOpenRequiresPath(t *testing.T) {
	if _, err := Open(" \n "); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("empty path error = %v", err)
	}
}
