// aerodesk-client manages directory pairing and the local paired-PC list.
package main

import (
	"bufio"
	"context"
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
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("usage: aerodesk-client devices")
	}
	items, err := devices.List()
	if err != nil {
		return err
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
	return errors.New("usage: aerodesk-client pair|devices|forget|host invite|host devices|host approve|host revoke")
}
