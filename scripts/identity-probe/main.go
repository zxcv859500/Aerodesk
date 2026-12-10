// Command identity-probe returns the current Windows client identity's public
// device ID for the ephemeral installer lifecycle smoke test.
package main

import (
	"fmt"
	"os"

	"github.com/zxcv859500/Aerodesk/internal/clientidentity"
)

func main() {
	identity, err := clientidentity.NewStore().LoadOrCreate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(identity.DeviceID())
}
