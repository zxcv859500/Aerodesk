//go:build windows

package clientidentity

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/danieljoos/wincred"
)

const (
	helperModeEnv  = "AERODESK_IDENTITY_HELPER_MODE"
	helperSvcEnv   = "AERODESK_IDENTITY_HELPER_SERVICE"
	helperOutEnv   = "AERODESK_IDENTITY_HELPER_OUTPUT"
	helperGateEnv  = "AERODESK_IDENTITY_HELPER_GATE"
	helperReadyEnv = "AERODESK_IDENTITY_HELPER_READY"
)

type identitySnapshot struct {
	PublicKey string `json:"publicKey"`
	DeviceID  string `json:"deviceId"`
}

func TestWindowsStoreSubprocessHelper(t *testing.T) {
	mode := os.Getenv(helperModeEnv)
	if mode == "" {
		return
	}

	if readyPath := os.Getenv(helperReadyEnv); readyPath != "" {
		if err := os.WriteFile(readyPath, []byte("ready"), 0o600); err != nil {
			t.Fatal(err)
		}
		gatePath := os.Getenv(helperGateEnv)
		deadline := time.Now().Add(20 * time.Second)
		for {
			if _, err := os.Stat(gatePath); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for concurrent-start gate")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	store := newStore(os.Getenv(helperSvcEnv), defaultAccount)
	var identity *Identity
	var err error
	switch mode {
	case "create", "load-or-create":
		identity, err = store.LoadOrCreate()
	case "load":
		identity, err = store.Load()
	default:
		t.Fatalf("unknown helper mode %q", mode)
	}
	if err != nil {
		t.Fatal(err)
	}
	if identity == nil {
		t.Fatal("identity was not found")
	}

	result := identitySnapshot{PublicKey: hex.EncodeToString(identity.PublicKey()), DeviceID: identity.DeviceID()}
	file, err := os.Create(os.Getenv(helperOutEnv))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(file).Encode(result); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsCredentialManagerStorePersistsAcrossProcesses(t *testing.T) {
	service := uniqueService(t)
	store := newStore(service, defaultAccount)
	t.Cleanup(func() {
		if err := store.Delete(); err != nil {
			t.Errorf("clean up test identity: %v", err)
		}
	})

	if identity, err := store.Load(); err != nil || identity != nil {
		t.Fatalf("missing identity load = (%v, %v), want (nil, nil)", identity, err)
	}

	created := runStoreHelper(t, "create", service, "", "")
	reloaded := runStoreHelper(t, "load", service, "", "")
	if created != reloaded {
		t.Fatalf("separate process loaded identity %+v, want %+v", reloaded, created)
	}
	if got := len(created.PublicKey); got != 64 {
		t.Fatalf("public key hex length = %d, want 64", got)
	}
	if got := len(created.DeviceID); got != 64 {
		t.Fatalf("device ID length = %d, want 64", got)
	}
	credential, err := wincred.GetGenericCredential(store.targetName())
	if err != nil {
		t.Fatal(err)
	}
	defer clear(credential.CredentialBlob)
	if credential.UserName != defaultAccount {
		t.Fatalf("credential user name = %q, want %q", credential.UserName, defaultAccount)
	}
	if credential.Persist != wincred.PersistLocalMachine {
		t.Fatalf("credential persistence = %d, want local-machine non-roaming persistence", credential.Persist)
	}
	if len(credential.CredentialBlob) != 32 {
		t.Fatalf("credential blob length = %d, want 32-byte Ed25519 seed", len(credential.CredentialBlob))
	}

	identity, err := store.Load()
	if err != nil || identity == nil {
		t.Fatalf("load after helper processes = (%v, %v), want identity", identity, err)
	}
	message := []byte("aerodesk-directory-v1\npairing-status\npair-id\n" + identity.DeviceID() + "\nrequest-id")
	if !ed25519.Verify(identity.PublicKey(), message, identity.Sign(message)) {
		t.Fatal("Credential Manager identity signature failed verification")
	}

	if err := store.Delete(); err != nil {
		t.Fatal(err)
	}
	if identity, err := store.Load(); err != nil || identity != nil {
		t.Fatalf("identity after delete = (%v, %v), want (nil, nil)", identity, err)
	}
	if err := store.Delete(); err != nil {
		t.Fatalf("second delete was not idempotent: %v", err)
	}
}

func TestWindowsCredentialManagerConcurrentFirstLaunchesShareIdentity(t *testing.T) {
	const processCount = 6
	service := uniqueService(t)
	store := newStore(service, defaultAccount)
	t.Cleanup(func() {
		if err := store.Delete(); err != nil {
			t.Errorf("clean up test identity: %v", err)
		}
	})

	root := t.TempDir()
	gate := filepath.Join(root, "start")
	type process struct {
		cmd    *exec.Cmd
		cancel context.CancelFunc
		output bytes.Buffer
		result string
	}
	processes := make([]*process, processCount)
	for i := range processes {
		p := &process{result: filepath.Join(root, fmt.Sprintf("result-%d.json", i))}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		p.cancel = cancel
		p.cmd = exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsStoreSubprocessHelper$")
		p.cmd.Stdout = &p.output
		p.cmd.Stderr = &p.output
		p.cmd.Env = append(os.Environ(), helperModeEnv+"=load-or-create", helperSvcEnv+"="+service,
			helperOutEnv+"="+p.result, helperGateEnv+"="+gate,
			helperReadyEnv+"="+filepath.Join(root, fmt.Sprintf("ready-%d", i)))
		if err := p.cmd.Start(); err != nil {
			for _, started := range processes[:i] {
				if started != nil && started.cmd.Process != nil {
					started.cancel()
					_ = started.cmd.Process.Kill()
					_ = started.cmd.Wait()
				}
			}
			t.Fatalf("start helper process %d: %v", i, err)
		}
		processes[i] = p
	}

	deadline := time.Now().Add(20 * time.Second)
	for {
		ready := 0
		for i := range processes {
			if _, err := os.Stat(filepath.Join(root, fmt.Sprintf("ready-%d", i))); err == nil {
				ready++
			}
		}
		if ready == processCount {
			break
		}
		if time.Now().After(deadline) {
			for _, p := range processes {
				p.cancel()
				_ = p.cmd.Process.Kill()
				_ = p.cmd.Wait()
			}
			t.Fatalf("only %d/%d helper processes reached the start gate", ready, processCount)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(gate, []byte("go"), 0o600); err != nil {
		for _, p := range processes {
			p.cancel()
			_ = p.cmd.Process.Kill()
			_ = p.cmd.Wait()
		}
		t.Fatal(err)
	}

	results := make([]identitySnapshot, processCount)
	var wg sync.WaitGroup
	for i, p := range processes {
		wg.Add(1)
		go func(i int, p *process) {
			defer wg.Done()
			defer p.cancel()
			if err := p.cmd.Wait(); err != nil {
				t.Errorf("helper process %d failed: %v\n%s", i, err, p.output.String())
				return
			}
			data, err := os.ReadFile(p.result)
			if err != nil {
				t.Errorf("read helper process %d result: %v", i, err)
				return
			}
			if err := json.Unmarshal(data, &results[i]); err != nil {
				t.Errorf("decode helper process %d result: %v", i, err)
			}
		}(i, p)
	}
	wg.Wait()
	for i := 1; i < len(results); i++ {
		if results[i] != results[0] {
			t.Fatalf("concurrent first-launch identities differ: result 0=%+v result %d=%+v", results[0], i, results[i])
		}
	}
}

func runStoreHelper(t *testing.T, mode, service, gate, ready string) identitySnapshot {
	t.Helper()
	resultPath := filepath.Join(t.TempDir(), "result.json")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsStoreSubprocessHelper$")
	cmd.Env = append(os.Environ(), helperModeEnv+"="+mode, helperSvcEnv+"="+service,
		helperOutEnv+"="+resultPath, helperGateEnv+"="+gate, helperReadyEnv+"="+ready)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run %s helper: %v\n%s", mode, err, output)
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var result identitySnapshot
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func uniqueService(t *testing.T) string {
	t.Helper()
	return "io.aerodesk.test." + fmt.Sprintf("%x", sha256.Sum256([]byte(t.Name()+t.TempDir())))
}
