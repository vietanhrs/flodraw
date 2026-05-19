// Command backend is the flodraw API server: REST endpoints and a realtime
// collaboration WebSocket. See docs/technical-design.md and docs/api/openapi.yaml.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
