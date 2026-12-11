// aerodesk-engine is the native host's WebRTC sidecar and the public signaling service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/zxcv859500/Aerodesk/internal/directory"
	"github.com/zxcv859500/Aerodesk/internal/host"
	"github.com/zxcv859500/Aerodesk/internal/relay"
	"github.com/zxcv859500/Aerodesk/internal/viewer"
	"github.com/zxcv859500/Aerodesk/web"
)

func main() {
	log.SetOutput(os.Stderr)
	log.SetFlags(log.Ldate | log.Ltime | log.LUTC)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func splitEnv(name string) []string {
	var values []string
	for _, value := range strings.Split(os.Getenv(name), ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func parseTURNCredentialTTL(value string) (time.Duration, error) {
	if value == "" {
		return 0, nil
	}
	ttl, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("AERODESK_TURN_CREDENTIAL_TTL must be a duration between 1m and 24h: %w", err)
	}
	if ttl < time.Minute || ttl > 24*time.Hour {
		return 0, errors.New("AERODESK_TURN_CREDENTIAL_TTL must be between 1m and 24h")
	}
	return ttl, nil
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: aerodesk-engine relay [--listen 127.0.0.1:3000] | host | viewer")
	}
	switch args[0] {
	case "host":
		if len(args) != 1 {
			return errors.New("host takes configuration from AERODESK_* environment variables")
		}
		engine, err := host.New(host.Config{
			RelayURL: os.Getenv("AERODESK_RELAY_URL"), Room: os.Getenv("AERODESK_ROOM"), Token: os.Getenv("AERODESK_TOKEN"),
			HostKey: os.Getenv("AERODESK_HOST_KEY"), SessionID: os.Getenv("AERODESK_SESSION_ID"),
			Authorization: os.Getenv("AERODESK_SESSION_AUTHORIZATION"),
			ForceRelay:    os.Getenv("AERODESK_FORCE_RELAY") == "1",
		}, os.Stdin, os.Stdout)
		if err != nil {
			return err
		}
		return engine.Run(ctx)
	case "viewer":
		if len(args) != 1 {
			return errors.New("viewer takes configuration from AERODESK_* environment variables")
		}
		engine, err := viewer.New(viewer.Config{
			RelayURL: os.Getenv("AERODESK_RELAY_URL"), SessionID: os.Getenv("AERODESK_SESSION_ID"),
			Authorization: os.Getenv("AERODESK_SESSION_AUTHORIZATION"),
			ForceRelay:    os.Getenv("AERODESK_FORCE_RELAY") == "1",
		}, os.Stdin, os.Stdout)
		if err != nil {
			return err
		}
		return engine.Run(ctx)
	case "relay":
		flags := flag.NewFlagSet("relay", flag.ContinueOnError)
		listen := flags.String("listen", "127.0.0.1:3000", "HTTP listener; use an HTTPS reverse proxy for internet access")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 {
			return errors.New("unexpected relay argument")
		}
		credentialTTL, err := parseTURNCredentialTTL(os.Getenv("AERODESK_TURN_CREDENTIAL_TTL"))
		if err != nil {
			return err
		}
		var directoryService *directory.Service
		if path := os.Getenv("AERODESK_DIRECTORY_PATH"); path != "" {
			directoryService, err = directory.Open(path, os.Getenv("AERODESK_HOST_KEY"))
			if err != nil {
				return fmt.Errorf("open device directory: %w", err)
			}
		}
		relayConfig := relay.Config{
			HostKey: os.Getenv("AERODESK_HOST_KEY"), TURNSecret: os.Getenv("AERODESK_TURN_SECRET"),
			TURNURLs: splitEnv("AERODESK_TURN_URLS"), STUNURLs: splitEnv("AERODESK_STUN_URLS"),
			CredentialTTL: credentialTTL,
		}
		if directoryService != nil {
			relayConfig.SessionPublicKey = directoryService.SessionPublicKey()
			relayConfig.SessionActive = directoryService.SessionActive
		}
		service, err := relay.New(relayConfig)
		if err != nil {
			return err
		}
		defer service.Close()
		if directoryService != nil {
			directoryService.SetSessionInvalidator(service.CloseSession)
		}
		mux := http.NewServeMux()
		if directoryService != nil {
			mux.Handle("/api/directory/", http.StripPrefix("/api/directory", directoryService.Handler()))
		}
		mux.Handle("/ws", service.Handler())
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" && r.Method != "HEAD" {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = fmt.Fprintln(w, "ok")
		})
		files := http.FileServer(http.FS(web.Assets))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" && r.Method != "HEAD" {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			switch r.URL.Path {
			case "/", "/index.html", "/app.js", "/input.js", "/recovery.js", "/telemetry.js", "/resolution.js", "/turn-credentials.js", "/style.css":
				files.ServeHTTP(w, r)
			default:
				http.NotFound(w, r)
			}
		})
		server := &http.Server{Addr: *listen, Handler: headers(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 * 1024}
		done := make(chan error, 1)
		go func() { done <- server.ListenAndServe() }()
		log.Printf("AeroDesk relay listening on %s; HTTPS proxy required for internet access", *listen)
		select {
		case err := <-done:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-ctx.Done():
			_ = service.Close()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return server.Shutdown(shutdownCtx)
		}
	default:
		return errors.New("unknown command: use relay, host, or viewer")
	}
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; media-src 'self' blob:; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		next.ServeHTTP(w, r)
	})
}
