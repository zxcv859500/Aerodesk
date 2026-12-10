// aerodesk-client manages directory pairing and the local paired-PC list.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/clientidentity"
	"github.com/zxcv859500/Aerodesk/internal/devicelist"
	"github.com/zxcv859500/Aerodesk/internal/directoryclient"
)

type identityLoader func() (directoryclient.Signer, error)
type clientBuilder func(string, directoryclient.Signer) (*directoryclient.Client, error)

type pairedDeviceStore interface {
	List() ([]devicelist.Device, error)
	Upsert(devicelist.Device) error
	Remove(string) error
}

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, input io.Reader, output io.Writer) error {
	configPath, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("find user configuration directory: %w", err)
	}
	list, err := devicelist.Open(filepath.Join(configPath, "AeroDesk", "paired-devices.json"))
	if err != nil {
		return err
	}
	return runWith(ctx, args, input, output, list,
		func() (directoryclient.Signer, error) {
			return clientidentity.NewStore().LoadOrCreate()
		},
		func(endpoint string, signer directoryclient.Signer) (*directoryclient.Client, error) {
			return directoryclient.New(endpoint, signer)
		},
	)
}

func runWith(
	ctx context.Context,
	args []string,
	input io.Reader,
	output io.Writer,
	devices pairedDeviceStore,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	if len(args) == 0 {
		return usageError()
	}
	switch args[0] {
	case "pair":
		return pairCommand(ctx, args[1:], input, output, devices, loadIdentity, buildClient)
	case "devices":
		return devicesCommand(ctx, args[1:], output, devices, loadIdentity, buildClient)
	case "forget":
		return forgetCommand(args[1:], output, devices)
	case "session":
		return sessionCommand(ctx, args[1:], output, devices, loadIdentity, buildClient)
	case "host":
		return hostCommand(ctx, args[1:], output, loadIdentity, buildClient)
	default:
		return usageError()
	}
}

func pairCommand(
	ctx context.Context,
	args []string,
	input io.Reader,
	output io.Writer,
	devices pairedDeviceStore,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	flags := flag.NewFlagSet("pair", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	endpoint := flags.String("directory", "", "directory API base URL")
	name := flags.String("name", "Paired PC", "local display name")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *endpoint == "" {
		return errors.New("usage: aerodesk-client pair --directory https://relay.example/api/directory [--name NAME] (then enter the pairing code)")
	}
	displayName := strings.TrimSpace(*name)
	if displayName == "" || len(displayName) > 128 {
		return errors.New("display name must contain 1 to 128 UTF-8 bytes")
	}
	if _, err := fmt.Fprint(output, "Pairing code: "); err != nil {
		return err
	}
	code, err := bufio.NewReader(input).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read pairing code: %w", err)
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return errors.New("pairing code is required")
	}
	signer, err := loadIdentity()
	if err != nil {
		return fmt.Errorf("load client identity: %w", err)
	}
	client, err := buildClient(*endpoint, signer)
	if err != nil {
		return err
	}
	pairing, err := client.RedeemInvitation(ctx, code)
	if err != nil {
		return err
	}
	record := devicelist.Device{
		PairID: pairing.PairID, HostID: pairing.HostID,
		HostPublicKey: pairing.HostPublicKey, DirectoryURL: *endpoint,
		DisplayName: displayName, AddedAt: time.Now().UTC(),
	}
	if err := devices.Upsert(record); err != nil {
		return fmt.Errorf("save paired PC: %w", err)
	}
	_, err = fmt.Fprintf(output, "Saved %s (%s). Run `aerodesk-client devices` to refresh pairing status.\n", record.DisplayName, record.HostID[:12])
	return err
}

func devicesCommand(
	ctx context.Context,
	args []string,
	output io.Writer,
	devices pairedDeviceStore,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	flags := flag.NewFlagSet("devices", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	jsonOutput := flags.Bool("json", false, "write device status as JSON for the desktop client")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("usage: aerodesk-client devices [--json]")
	}
	items, err := devices.List()
	if err != nil {
		return err
	}
	if *jsonOutput {
		return devicesJSONCommand(ctx, items, output, loadIdentity, buildClient)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(output, "No paired PCs are saved on this user account.")
		return err
	}
	signer, err := loadIdentity()
	if err != nil {
		return fmt.Errorf("load client identity: %w", err)
	}
	var statusErrors []error
	for _, item := range items {
		client, err := buildClient(item.DirectoryURL, signer)
		if err != nil {
			_, _ = fmt.Fprintf(output, "%s\t%s\tstatus unavailable\n", item.DisplayName, item.HostID[:12])
			statusErrors = append(statusErrors, err)
			continue
		}
		status, err := client.PairingStatus(ctx, item.PairID)
		if err != nil {
			_, _ = fmt.Fprintf(output, "%s\t%s\tstatus unavailable\n", item.DisplayName, item.HostID[:12])
			statusErrors = append(statusErrors, fmt.Errorf("refresh %s: %w", item.DisplayName, err))
			continue
		}
		if status.HostID != item.HostID || !equalBytes(status.HostPublicKey, item.HostPublicKey) {
			_, _ = fmt.Fprintf(output, "%s\t%s\tidentity changed\n", item.DisplayName, item.HostID[:12])
			statusErrors = append(statusErrors, fmt.Errorf("refresh %s: host identity changed", item.DisplayName))
			continue
		}
		_, _ = fmt.Fprintf(output, "%s\t%s\t%s\t%s\n", item.DisplayName, item.HostID[:12], status.State, status.Presence)
	}
	return errors.Join(statusErrors...)
}

type deviceStatusJSON struct {
	PairID          string    `json:"pairId"`
	HostID          string    `json:"hostId"`
	DirectoryURL    string    `json:"directoryUrl"`
	DisplayName     string    `json:"displayName"`
	AddedAt         time.Time `json:"addedAt"`
	State           string    `json:"state"`
	Presence        string    `json:"presence"`
	IdentityChanged bool      `json:"identityChanged"`
	StatusAvailable bool      `json:"statusAvailable"`
}

func devicesJSONCommand(
	ctx context.Context,
	items []devicelist.Device,
	output io.Writer,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	result := make([]deviceStatusJSON, 0, len(items))
	if len(items) > 0 {
		signer, err := loadIdentity()
		if err != nil {
			return fmt.Errorf("load client identity: %w", err)
		}
		for _, item := range items {
			entry := deviceStatusJSON{
				PairID: item.PairID, HostID: item.HostID, DirectoryURL: item.DirectoryURL, DisplayName: item.DisplayName,
				AddedAt: item.AddedAt, State: "unknown", Presence: "unknown",
			}
			client, err := buildClient(item.DirectoryURL, signer)
			if err == nil {
				var status directoryclient.PairingStatus
				status, err = client.PairingStatus(ctx, item.PairID)
				if err == nil {
					entry.StatusAvailable = true
					entry.State, entry.Presence = status.State, status.Presence
					entry.IdentityChanged = status.HostID != item.HostID || !equalBytes(status.HostPublicKey, item.HostPublicKey)
					if entry.IdentityChanged {
						entry.State = "identity-changed"
					}
				}
			}
			result = append(result, entry)
		}
	}
	return json.NewEncoder(output).Encode(struct {
		Devices []deviceStatusJSON `json:"devices"`
	}{Devices: result})
}

type sessionJSON struct {
	SessionID      string    `json:"sessionId"`
	PairID         string    `json:"pairId"`
	HostID         string    `json:"hostId,omitempty"`
	State          string    `json:"state"`
	ExpiresAt      time.Time `json:"expiresAt,omitempty"`
	Authorization  string    `json:"authorization,omitempty"`
	OutcomeUnknown bool      `json:"outcomeUnknown,omitempty"`
}

func sessionCommand(
	ctx context.Context,
	args []string,
	output io.Writer,
	devices pairedDeviceStore,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	if len(args) == 0 {
		return errors.New("usage: aerodesk-client session request|status|cancel ...")
	}
	switch args[0] {
	case "request":
		flags := flag.NewFlagSet("session request", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		pairID := flags.String("pair-id", "", "saved pair ID")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *pairID == "" {
			return errors.New("usage: aerodesk-client session request --pair-id ID")
		}
		device, client, status, err := clientForPair(ctx, *pairID, devices, loadIdentity, buildClient)
		if err != nil {
			return err
		}
		if status.State != "approved" {
			return errors.New("the saved pairing is not approved")
		}
		session, err := client.RequestSessionForHost(ctx, device.PairID, device.HostID, device.HostPublicKey)
		var unknown *directoryclient.SessionRequestOutcomeUnknownError
		if err != nil && !errors.As(err, &unknown) {
			return err
		}
		result := sessionJSON{
			SessionID: session.SessionID, PairID: session.PairID, HostID: session.HostID,
			State: session.State, ExpiresAt: session.ExpiresAt,
			OutcomeUnknown: unknown != nil,
		}
		return json.NewEncoder(output).Encode(result)
	case "status":
		flags := flag.NewFlagSet("session status", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		pairID := flags.String("pair-id", "", "saved pair ID")
		sessionID := flags.String("session-id", "", "session ID")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *pairID == "" || *sessionID == "" {
			return errors.New("usage: aerodesk-client session status --pair-id ID --session-id ID")
		}
		device, client, _, err := clientForPair(ctx, *pairID, devices, loadIdentity, buildClient)
		if err != nil {
			return err
		}
		session, err := client.SessionStatus(ctx, *sessionID, device.PairID)
		if err != nil {
			var httpError *directoryclient.HTTPError
			if errors.As(err, &httpError) && (httpError.StatusCode == 404 || httpError.StatusCode == 410) {
				return json.NewEncoder(output).Encode(sessionJSON{SessionID: *sessionID, PairID: device.PairID, State: "missing"})
			}
			return err
		}
		if session.HostID != "" && session.HostID != device.HostID {
			return errors.New("session host identity no longer matches the saved pairing")
		}
		return json.NewEncoder(output).Encode(sessionJSON{
			SessionID: session.SessionID, PairID: session.PairID, HostID: session.HostID,
			State: session.State, ExpiresAt: session.ExpiresAt, Authorization: session.Authorization,
		})
	case "cancel", "end":
		flags := flag.NewFlagSet("session cancel", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		pairID := flags.String("pair-id", "", "saved pair ID")
		sessionID := flags.String("session-id", "", "session ID")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *pairID == "" || *sessionID == "" {
			return errors.New("usage: aerodesk-client session cancel --pair-id ID --session-id ID")
		}
		device, client, _, err := clientForPair(ctx, *pairID, devices, loadIdentity, buildClient)
		if err != nil {
			return err
		}
		if err := client.EndSession(ctx, *sessionID, device.PairID, "viewer"); err != nil {
			return err
		}
		return json.NewEncoder(output).Encode(sessionJSON{SessionID: *sessionID, PairID: device.PairID, State: "ended"})
	default:
		return errors.New("usage: aerodesk-client session request|status|cancel ...")
	}
}

func clientForPair(
	ctx context.Context,
	pairID string,
	devices pairedDeviceStore,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) (devicelist.Device, *directoryclient.Client, directoryclient.PairingStatus, error) {
	items, err := devices.List()
	if err != nil {
		return devicelist.Device{}, nil, directoryclient.PairingStatus{}, err
	}
	var selected *devicelist.Device
	for index := range items {
		if items[index].PairID == pairID {
			selected = &items[index]
			break
		}
	}
	if selected == nil {
		return devicelist.Device{}, nil, directoryclient.PairingStatus{}, errors.New("the selected PC is not saved on this user account")
	}
	signer, err := loadIdentity()
	if err != nil {
		return devicelist.Device{}, nil, directoryclient.PairingStatus{}, fmt.Errorf("load client identity: %w", err)
	}
	client, err := buildClient(selected.DirectoryURL, signer)
	if err != nil {
		return devicelist.Device{}, nil, directoryclient.PairingStatus{}, err
	}
	status, err := client.PairingStatus(ctx, selected.PairID)
	if err != nil {
		return devicelist.Device{}, nil, directoryclient.PairingStatus{}, err
	}
	if status.HostID != selected.HostID || !equalBytes(status.HostPublicKey, selected.HostPublicKey) {
		return devicelist.Device{}, nil, directoryclient.PairingStatus{}, errors.New("the saved pairing host identity has changed")
	}
	return *selected, client, status, nil
}

func forgetCommand(args []string, output io.Writer, devices pairedDeviceStore) error {
	flags := flag.NewFlagSet("forget", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	pairID := flags.String("pair-id", "", "pair ID to remove from this local list")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *pairID == "" {
		return errors.New("usage: aerodesk-client forget --pair-id ID (removes only the local list entry)")
	}
	if err := devices.Remove(*pairID); err != nil {
		return err
	}
	_, err := fmt.Fprintln(output, "Removed the PC from this local list. The host pairing remains unchanged.")
	return err
}

func hostCommand(
	ctx context.Context,
	args []string,
	output io.Writer,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	if len(args) == 0 {
		return errors.New("usage: aerodesk-client host invite|devices|approve|revoke ...")
	}
	switch args[0] {
	case "invite":
		flags := flag.NewFlagSet("host invite", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		endpoint := flags.String("directory", "", "directory API base URL")
		if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *endpoint == "" {
			return errors.New("usage: aerodesk-client host invite --directory URL (requires AERODESK_HOST_KEY)")
		}
		hostKey := os.Getenv("AERODESK_HOST_KEY")
		if hostKey == "" {
			return errors.New("AERODESK_HOST_KEY is required for host registration")
		}
		signer, err := loadIdentity()
		if err != nil {
			return fmt.Errorf("load host identity: %w", err)
		}
		client, err := buildClient(*endpoint, signer)
		if err != nil {
			return err
		}
		hostID, err := client.BootstrapHost(ctx, hostKey)
		if err != nil {
			return err
		}
		_, presenceErr := client.Heartbeat(ctx)
		invitation, err := client.CreateInvitation(ctx, time.Now().UTC().Add(4*time.Minute).Truncate(time.Second))
		if err != nil {
			return err
		}
		if presenceErr != nil {
			if _, err := fmt.Fprintf(output, "Warning: host presence refresh failed: %v\n", presenceErr); err != nil {
				return err
			}
		}
		_, err = fmt.Fprintf(output, "Host %s\nPairing code: %s\nExpires: %s\n", hostID, invitation.Code, invitation.ExpiresAt.Format(time.RFC3339))
		return err
	case "devices", "approve", "revoke":
		return hostActionCommand(ctx, args, output, loadIdentity, buildClient)
	default:
		return errors.New("usage: aerodesk-client host invite|devices|approve|revoke ...")
	}
}

func hostActionCommand(
	ctx context.Context,
	args []string,
	output io.Writer,
	loadIdentity identityLoader,
	buildClient clientBuilder,
) error {
	command := args[0]
	flags := flag.NewFlagSet("host "+command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	endpoint := flags.String("directory", "", "directory API base URL")
	pairID := flags.String("pair-id", "", "pair ID")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *endpoint == "" || (command != "devices" && *pairID == "") {
		return errors.New("usage: aerodesk-client host devices --directory URL | host approve|revoke --directory URL --pair-id ID")
	}
	signer, err := loadIdentity()
	if err != nil {
		return fmt.Errorf("load host identity: %w", err)
	}
	client, err := buildClient(*endpoint, signer)
	if err != nil {
		return err
	}
	switch command {
	case "devices":
		_, _ = client.Heartbeat(ctx)
		list, err := client.ListDevices(ctx)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(output, "Host presence: %s\n", list.Presence); err != nil {
			return err
		}
		for _, device := range list.Devices {
			if _, err := fmt.Fprintf(output, "%s\t%s\t%s\n", device.PairID, device.ClientID, device.State); err != nil {
				return err
			}
		}
		return nil
	case "approve":
		err = client.ApprovePairing(ctx, *pairID)
	case "revoke":
		err = client.RevokePairing(ctx, *pairID)
	}
	if err != nil {
		return err
	}
	_, _ = client.Heartbeat(ctx)
	_, err = fmt.Fprintf(output, "Pair %s: %s\n", *pairID, map[string]string{"approve": "approved", "revoke": "revoked"}[command])
	return err
}

func equalBytes(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func usageError() error {
	return errors.New("usage: aerodesk-client pair|devices|forget|session request|session status|session cancel|host invite|host devices|host approve|host revoke")
}
