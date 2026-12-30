// See LICENSE file in the project root for license information.

// Command rstream forwards local services through outbound tunnels and
// connects to private services and remote machines.
//
// Use rstream forward to publish a service, rstream nc to connect to a
// private byte stream and rstream webtty client to open a remote terminal.
// The local MCP server runs over standard input and output with
// rstream mcp serve.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/rstreamlabs/rstream-go/cmd/rstream/cmd"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd.ExecuteContext(ctx)
}
