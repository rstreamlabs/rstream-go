// See LICENSE file in the project root for license information.

// api-list-tunnels lists all active tunnels registered with the rstream engine
// and prints them as JSON. It uses only the rstream config API — no server-side
// tunnel is created — making it ideal for service discovery and health checks.
//
// Run: go run .

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/config"
)

func main() {
	kind := flag.String("kind", "tunnels", "inventory to list: tunnels, clients or both")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := run(ctx, *kind); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, kind string) error {
	if kind != "clients" && kind != "tunnels" && kind != "both" {
		return fmt.Errorf("unknown inventory kind %q", kind)
	}
	client, err := config.NewClientFromEnv()
	if err != nil {
		return err
	}
	defer client.Close()
	var clients *rstream.ListClientsResponse
	var tunnels *rstream.ListTunnelsResponse
	if kind != "tunnels" {
		clients, err = client.ListClients(ctx, &rstream.ListClientsParams{Filters: &rstream.ListClientsFilters{Status: rstream.StringPtr("online")}})
		if err != nil {
			return err
		}
	}
	if kind != "clients" {
		var params *rstream.ListTunnelsParams
		if kind == "both" {
			params = &rstream.ListTunnelsParams{Filters: &rstream.ListTunnelsFilters{Status: rstream.StringPtr("online")}}
		}
		tunnels, err = client.ListTunnels(ctx, params)
		if err != nil {
			return err
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	switch kind {
	case "clients":
		return enc.Encode(clients)
	case "tunnels":
		return enc.Encode(tunnels)
	default:
		return enc.Encode(struct {
			Clients *rstream.ListClientsResponse `json:"clients"`
			Tunnels *rstream.ListTunnelsResponse `json:"tunnels"`
		}{clients, tunnels})
	}
}
