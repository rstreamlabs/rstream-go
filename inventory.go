// See LICENSE file in the project root for license information.

package rstream

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/url"
	"slices"
	"time"

	"github.com/gorilla/websocket"
	"github.com/quic-go/quic-go/http3"
)

// InventorySnapshot contains the complete selected rows. Stale is true while
// reconnecting, until the Engine supplies another authoritative snapshot.
type InventorySnapshot struct {
	Clients []ClientProperties
	Tunnels []TunnelInventory
	Stale   bool
}

// InventoryChange contains the typed inventory payload of an Event.
// Only the field for the event's kind is populated.
type InventoryChange struct {
	Initial *InventorySnapshot
	Client  *ClientProperties
	Tunnel  *TunnelInventory
}

// InventoryChange decodes inventory events. Other event categories return nil.
func (e Event) InventoryChange() (*InventoryChange, error) { return e.inventoryChange(true, true) }

func (e Event) inventoryChange(clients, tunnels bool) (*InventoryChange, error) {
	switch e.Type {
	case "state.initial":
		var state struct{ Clients, Tunnels json.RawMessage }
		if err := json.Unmarshal(e.Object, &state); err != nil {
			return nil, fmt.Errorf("decode state.initial: %w", err)
		}
		snapshot := new(InventorySnapshot)
		var err error
		if clients {
			snapshot.Clients, err = inventoryRows[ClientProperties](state.Clients)
			if err != nil {
				return nil, fmt.Errorf("initial clients: %w", err)
			}
		}
		if tunnels {
			snapshot.Tunnels, err = inventoryRows[TunnelInventory](state.Tunnels)
			if err != nil {
				return nil, fmt.Errorf("initial tunnels: %w", err)
			}
		}
		return &InventoryChange{Initial: snapshot}, nil
	case "client.created", "client.updated", "client.deleted":
		if !clients {
			return nil, nil
		}
		var row ClientProperties
		if err := json.Unmarshal(e.Object, &row); err != nil {
			return nil, fmt.Errorf("decode %s: %w", e.Type, err)
		}
		if row.ID == "" {
			return nil, errors.New("client inventory change has no ID")
		}
		return &InventoryChange{Client: &row}, nil
	case "tunnel.created", "tunnel.updated", "tunnel.deleted":
		if !tunnels {
			return nil, nil
		}
		var row TunnelInventory
		if err := json.Unmarshal(e.Object, &row); err != nil {
			return nil, fmt.Errorf("decode %s: %w", e.Type, err)
		}
		if row.ID == nil || *row.ID == "" {
			return nil, errors.New("tunnel inventory change has no ID")
		}
		return &InventoryChange{Tunnel: &row}, nil
	default:
		return nil, nil
	}
}

func inventoryRows[T any](raw json.RawMessage) ([]T, error) {
	var rows []*T
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, errors.New("expected an inventory array")
	}
	result := make([]T, len(rows))
	for i, row := range rows {
		if row == nil {
			return nil, errors.New("expected an inventory object")
		}
		result[i] = *row
	}
	return result, nil
}

// WatchInventoryOptions selects the categories to follow. With neither filter
// set, both are included. Transport defaults to SSE, or may be "websocket".
type WatchInventoryOptions struct {
	Clients   *ListClientsFilters
	Tunnels   *ListTunnelsFilters
	Transport string
}

// WatchInventory calls handler serially with independent snapshots. It reconnects
// on transient network failures. Cancel ctx, close the client, or return an
// error from handler to stop. Use a goroutine to watch concurrently.
func (c *Client) WatchInventory(ctx context.Context, options WatchInventoryOptions, handler func(InventorySnapshot) error) error {
	if ctx == nil || handler == nil {
		return errors.New("watch context and handler are required")
	}
	ctx, finish, err := c.beginDial(ctx)
	if err != nil {
		return err
	}
	defer finish()
	transport := options.Transport
	if transport == "" {
		transport = "sse"
	}
	params := &WatchParams{Clients: options.Clients, Tunnels: options.Tunnels}
	includeClients := params.Clients != nil || params.Tunnels == nil
	includeTunnels := params.Tunnels != nil || params.Clients == nil
	var state InventorySnapshot
	delay := 250 * time.Millisecond
	for {
		ready := false
		var handlerErr error
		started := time.Now()
		err := c.watch(ctx, transport, params, true, func(ev Event) error {
			change, err := ev.inventoryChange(includeClients, includeTunnels)
			if err != nil {
				handlerErr = err
				return err
			}
			if change == nil {
				return nil
			}
			switch {
			case change.Initial != nil:
				state = *change.Initial
				ready = true
			case !ready:
				handlerErr = errors.New("inventory change arrived before the initial snapshot")
				return handlerErr
			case change.Client != nil:
				state.Clients = updateInventoryRows(state.Clients, *change.Client, ev.Type == "client.deleted", func(row ClientProperties) string { return row.ID })
			case change.Tunnel != nil:
				state.Tunnels = updateInventoryRows(state.Tunnels, *change.Tunnel, ev.Type == "tunnel.deleted", func(row TunnelInventory) string {
					if row.ID == nil {
						return ""
					}
					return *row.ID
				})
			}
			handlerErr = handler(state.clone())
			return handlerErr
		})
		if handlerErr != nil {
			return handlerErr
		}
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		if err != nil && !retryInventoryWatch(ctx, err, state.Stale) {
			return err
		}
		if ready {
			state.Stale = true
			if err := handler(state.clone()); err != nil {
				return err
			}
		}
		if time.Since(started) >= 30*time.Second {
			delay = 250 * time.Millisecond
		}
		if tlsConfigHasClientCertificate(c.TLSClientConfig) && err != nil {
			c.invalidateEngineDiscovery()
		}
		timer := time.NewTimer(delay/2 + time.Duration(rand.Int64N(int64(delay/2)+1)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return context.Cause(ctx)
		case <-timer.C:
		}
		delay = min(10*time.Second, 2*delay)
	}
}

func updateInventoryRows[T any](rows []T, row T, deleted bool, key func(T) string) []T {
	id := key(row)
	for i, previous := range rows {
		if key(previous) != id {
			continue
		}
		if deleted {
			return slices.Delete(rows, i, i+1)
		}
		rows[i] = row
		return rows
	}
	if deleted {
		return rows
	}
	return append(rows, row)
}

func (s InventorySnapshot) clone() InventorySnapshot {
	result := InventorySnapshot{Stale: s.Stale, Clients: slices.Clone(s.Clients), Tunnels: slices.Clone(s.Tunnels)}
	for i := range result.Clients {
		row := &result.Clients[i]
		row.Labels = cloneStringMap(row.Labels)
		row.UserID = clonePtr(row.UserID)
		row.WorkspaceID = clonePtr(row.WorkspaceID)
		row.ProjectID = clonePtr(row.ProjectID)
		row.ClusterID = clonePtr(row.ClusterID)
		row.Endpoint = clonePtr(row.Endpoint)
		row.Plan = clonePtr(row.Plan)
		row.Provider = clonePtr(row.Provider)
		row.Region = clonePtr(row.Region)
		row.Agent = clonePtr(row.Agent)
		row.Channel = clonePtr(row.Channel)
		row.Version = clonePtr(row.Version)
		row.OS = clonePtr(row.OS)
		row.Arch = clonePtr(row.Arch)
		row.ProtocolVersion = clonePtr(row.ProtocolVersion)
	}
	for i := range result.Tunnels {
		row := &result.Tunnels[i]
		row.TunnelProperties = cloneTunnelProperties(row.TunnelProperties)
	}
	return result
}

func retryInventoryWatch(ctx context.Context, err error, reconnecting bool) bool {
	var status *APIError
	if errors.As(err, &status) {
		switch status.StatusCode {
		case 408, 429, 500, 502, 503, 504:
			return true
		default:
			return false
		}
	}
	var ws *websocket.CloseError
	if errors.As(err, &ws) {
		switch ws.Code {
		case 1000, 1001, 1006, 1011, 1012, 1013:
			return true
		default:
			return false
		}
	}
	var alert tls.AlertError
	var op *net.OpError
	if errors.As(err, &alert) {
		return false
	}
	if errors.As(err, &op) && op.Op == "remote error" {
		// During maintenance a previously available route can return internal_error.
		// TLS over TCP wraps an unexported alert in net.OpError.
		const internalError tls.AlertError = 80
		return reconnecting && op.Err != nil && op.Err.Error() == internalError.Error()
	}
	if !retryableAPITransportError(ctx, 0, err) {
		return false
	}
	var h3 *http3.Error
	if errors.As(err, &h3) {
		// Engine closes QUIC with application code zero after draining.
		// An HTTP/3 peer can also signal a graceful close with H3_NO_ERROR.
		return h3.Remote && (h3.ErrorCode == 0 || h3.ErrorCode == http3.ErrCodeNoError)
	}
	// url.Error implements net.Error even when a verification callback rejected the peer.
	var requestErr *url.Error
	if errors.As(err, &requestErr) {
		err = requestErr.Err
	}
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, errWatchTimeout)
}
