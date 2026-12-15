// See LICENSE file in the project root for license information.

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"

	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/config"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	client, err := config.NewClientFromEnv()
	if err != nil {
		return err
	}
	defer client.Close()
	opts := rstream.WatchInventoryOptions{Tunnels: &rstream.ListTunnelsFilters{Status: rstream.StringPtr("online")}}
	return client.WatchInventory(ctx, opts, func(state rstream.InventorySnapshot) error {
		label := "current"
		if state.Stale {
			label = "last known"
		}
		if _, err := fmt.Printf("%s: %d online tunnels\n", label, len(state.Tunnels)); err != nil {
			return err
		}
		for _, row := range state.Tunnels {
			id, name := "", ""
			if row.ID != nil {
				id = *row.ID
			}
			if row.Name != nil {
				name = *row.Name
			}
			if _, err := fmt.Println(" ", id, name); err != nil {
				return err
			}
		}
		return nil
	})
}
