// Local-only TURN service for integration tests. Production uses deploy/coturn.
package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pion/turn/v5"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:0", "loopback UDP listen address")
	flag.Parse()
	secret := os.Getenv("AERODESK_TURN_SECRET")
	if len(secret) < 32 {
		fmt.Fprintln(os.Stderr, "test TURN secret must be at least 32 characters")
		os.Exit(1)
	}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "test TURN listener must use a loopback UDP address")
		os.Exit(1)
	}
	address := net.ParseIP(host)
	if address == nil || !address.IsLoopback() || address.To4() == nil {
		fmt.Fprintln(os.Stderr, "test TURN listener must use an IPv4 loopback address")
		os.Exit(1)
	}
	listener, err := net.ListenPacket("udp4", *listen)
	if err != nil {
		panic(err)
	}
	server, err := turn.NewServer(turn.ServerConfig{
		Realm: "aerodesk.test",
		AuthHandler: func(request *turn.RequestAttributes) (string, []byte, bool) {
			expires, err := strconv.ParseInt(strings.SplitN(request.Username, ":", 2)[0], 10, 64)
			if err != nil || expires < time.Now().Unix() {
				return "", nil, false
			}
			mac := hmac.New(sha1.New, []byte(secret))
			_, _ = mac.Write([]byte(request.Username))
			password := base64.StdEncoding.EncodeToString(mac.Sum(nil))
			return request.Username, turn.GenerateAuthKey(request.Username, request.Realm, password), true
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn: listener,
			RelayAddressGenerator: &turn.RelayAddressGeneratorStatic{
				RelayAddress: net.ParseIP("127.0.0.1"), Address: "127.0.0.1",
			},
			PermissionHandler: func(_ net.Addr, peerIP net.IP) bool { return peerIP.IsLoopback() },
		}},
	})
	if err != nil {
		panic(err)
	}
	defer server.Close()
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"port": listener.LocalAddr().(*net.UDPAddr).Port,
	})
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	<-stop
}
