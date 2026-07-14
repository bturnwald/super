package ws

import (
	"bas-supervisor/internal/bus"
	"bas-supervisor/internal/engine"
	"bas-supervisor/internal/safeguard"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Allow all origins during development. Restrict before production.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Hub manages all active WebSocket connections.
// It subscribes once to the event bus and fans out to connected clients.
type Hub struct {
	eng *engine.Engine
	bus *bus.Bus

	mu        sync.RWMutex
	clients   map[*Client]struct{}
	pathSubs  map[string]map[*Client]struct{} // point path → subscribed clients
	allSubs   map[*Client]struct{}            // clients subscribed to every point
	sheetSubs map[string]map[*Client]struct{} // sheet ID → subscribed clients
}

func NewHub(eng *engine.Engine, b *bus.Bus) *Hub {
	return &Hub{
		eng:       eng,
		bus:       b,
		clients:   make(map[*Client]struct{}),
		pathSubs:  make(map[string]map[*Client]struct{}),
		allSubs:   make(map[*Client]struct{}),
		sheetSubs: make(map[string]map[*Client]struct{}),
	}
}

// Run subscribes to the bus and dispatches events until ctx is cancelled.
// Must be called in a goroutine before the server starts accepting connections.
func (h *Hub) Run(ctx context.Context) {
	ch, unsub := h.bus.SubscribeAll()
	defer unsub()

	for {
		select {
		case event := <-ch:
			safeguard.Try("ws.hub.broadcast", func() { h.broadcast(event) })
		case <-ctx.Done():
			return
		}
	}
}

// ServeHTTP upgrades an incoming HTTP request to a WebSocket connection.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws: upgrade: %v", err)
		return
	}

	c := &Client{
		hub:  h,
		conn: conn,
		send: make(chan []byte, 256),
	}

	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()

	go c.writePump()
	go c.readPump()
}

// broadcast fans a bus event out to all clients that subscribed to that path.
func (h *Hub) broadcast(event bus.Event) {
	msg, err := json.Marshal(ValueMessage{
		Type:   "value",
		Path:   event.Path,
		Value:  event.Value.Raw,
		Status: uint8(event.Value.Status),
		Ts:     event.Value.Timestamp,
	})
	if err != nil {
		return
	}

	h.mu.RLock()
	pathClients := h.pathSubs[event.Path]
	allClients := h.allSubs
	h.mu.RUnlock()

	sent := make(map[*Client]struct{}, len(pathClients))
	for c := range pathClients {
		h.sendToClient(c, msg)
		sent[c] = struct{}{}
	}
	for c := range allClients {
		if _, already := sent[c]; !already {
			h.sendToClient(c, msg)
		}
	}
}

func (h *Hub) sendToClient(c *Client, msg []byte) {
	select {
	case c.send <- msg:
	default:
		// Client's send buffer is full — disconnect it.
		h.removeClient(c)
	}
}

// subscribe registers client c to receive events for path.
// Use path="*" to receive all events.
// Immediately sends the current value so the client doesn't have to wait for the next change.
func (h *Hub) subscribe(c *Client, path string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if path == "*" {
		h.allSubs[c] = struct{}{}
		return
	}

	if h.pathSubs[path] == nil {
		h.pathSubs[path] = make(map[*Client]struct{})
	}
	h.pathSubs[path][c] = struct{}{}

	// Push the current cached value so the client has something immediately.
	if pt, ok := h.eng.Registry().Point(path); ok {
		if msg, err := json.Marshal(ValueMessage{
			Type:   "value",
			Path:   pt.Path,
			Value:  pt.Current.Raw,
			Status: uint8(pt.Current.Status),
			Ts:     pt.Current.Timestamp,
		}); err == nil {
			select {
			case c.send <- msg:
			default:
			}
		}
	}
}

func (h *Hub) unsubscribe(c *Client, path string) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if path == "*" {
		delete(h.allSubs, c)
		return
	}
	if subs, ok := h.pathSubs[path]; ok {
		delete(subs, c)
		if len(subs) == 0 {
			delete(h.pathSubs, path)
		}
	}
}

func (h *Hub) subscribeSheet(c *Client, sheetID string) {
	h.mu.Lock()
	if h.sheetSubs[sheetID] == nil {
		h.sheetSubs[sheetID] = make(map[*Client]struct{})
	}
	h.sheetSubs[sheetID][c] = struct{}{}
	h.mu.Unlock()

	// Push the current slot snapshot immediately so the client doesn't wait for the next wave.
	_, exec, ok := h.eng.Sheet(sheetID)
	if !ok || exec == nil {
		return
	}
	if msg, err := json.Marshal(SheetSlotsMessage{
		Type:    "sheet_slots",
		SheetID: sheetID,
		Slots:   exec.AllSlotValues(),
	}); err == nil {
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (h *Hub) unsubscribeSheet(c *Client, sheetID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if subs, ok := h.sheetSubs[sheetID]; ok {
		delete(subs, c)
		if len(subs) == 0 {
			delete(h.sheetSubs, sheetID)
		}
	}
}

// PushSheetSlots broadcasts a slot values snapshot to all clients subscribed to that sheet.
// Called by the engine after each executor wave settles. Safe to call from any goroutine.
func (h *Hub) PushSheetSlots(sheetID string, slots map[string]map[string]any) {
	msg, err := json.Marshal(SheetSlotsMessage{
		Type:    "sheet_slots",
		SheetID: sheetID,
		Slots:   slots,
	})
	if err != nil {
		return
	}
	h.mu.RLock()
	subs := h.sheetSubs[sheetID]
	h.mu.RUnlock()
	for c := range subs {
		h.sendToClient(c, msg)
	}
}

func (h *Hub) removeClient(c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	delete(h.allSubs, c)
	for path, subs := range h.pathSubs {
		delete(subs, c)
		if len(subs) == 0 {
			delete(h.pathSubs, path)
		}
	}
	for id, subs := range h.sheetSubs {
		delete(subs, c)
		if len(subs) == 0 {
			delete(h.sheetSubs, id)
		}
	}
	close(c.send)
}

// ---- Message types ----

// ValueMessage is sent from server → client when a point value changes.
type ValueMessage struct {
	Type   string    `json:"type"`
	Path   string    `json:"path"`
	Value  any       `json:"value"`
	Status uint8     `json:"status"`
	Ts     time.Time `json:"ts"`
}

// SheetSlotsMessage is sent after every executor wave to subscribed sheet clients.
type SheetSlotsMessage struct {
	Type    string                    `json:"type"`
	SheetID string                    `json:"sheet_id"`
	Slots   map[string]map[string]any `json:"slots"`
}

// ErrorMessage is sent from server → client on error.
type ErrorMessage struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// ClientMessage is a message received from a connected client.
type ClientMessage struct {
	Action string `json:"action"` // "subscribe" | "unsubscribe" | "subscribe_all" | "write"
	Path   string `json:"path"`
	Value  any    `json:"value"`
}
