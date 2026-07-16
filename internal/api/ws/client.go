package ws

import (
	"bas-supervisor/internal/model"
	"bas-supervisor/internal/safeguard"
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 1024
)

// Client represents a single WebSocket connection.
type Client struct {
	hub  *Hub
	conn *websocket.Conn
	send chan []byte // outbound messages; closed by Hub.removeClient
}

// readPump reads messages from the WebSocket and dispatches actions to the hub.
// Runs in its own goroutine. Cleans up the client on exit.
func (c *Client) readPump() {
	defer func() {
		c.hub.removeClient(c)
		c.conn.Close()
	}()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			// CloseNoStatusReceived (1005) is what a browser reports when the
			// client closes without an explicit status code — exactly what
			// happens on every normal SPA navigation, since the React cleanup
			// in web/src/api/ws.ts calls ws.close() with no arguments. That's
			// expected/frequent, not an error worth logging.
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway, websocket.CloseAbnormalClosure, websocket.CloseNoStatusReceived) {
				log.Printf("ws: client read error: %v", err)
			}
			return
		}

		var msg ClientMessage
		if err := json.Unmarshal(raw, &msg); err != nil {
			c.sendError("invalid message format")
			continue
		}

		safeguard.Try("ws.client.handle", func() { c.handle(msg) })
	}
}

// writePump drains the send channel and writes to the WebSocket.
// Sends periodic pings to keep the connection alive.
func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("safeguard: recovered panic in ws.client.writePump: %v", r)
		}
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// Hub closed the channel — send a close frame and exit.
				_ = c.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// handle dispatches a client message to the appropriate hub action.
func (c *Client) handle(msg ClientMessage) {
	switch msg.Action {
	case "subscribe":
		if msg.Path == "" {
			c.sendError("subscribe requires a path")
			return
		}
		c.hub.subscribe(c, msg.Path)

	case "subscribe_all":
		c.hub.subscribe(c, "*")

	case "unsubscribe":
		if msg.Path == "" {
			c.sendError("unsubscribe requires a path")
			return
		}
		c.hub.unsubscribe(c, msg.Path)

	case "subscribe_sheet":
		if msg.Path == "" {
			c.sendError("subscribe_sheet requires sheet id in path field")
			return
		}
		c.hub.subscribeSheet(c, msg.Path)

	case "unsubscribe_sheet":
		if msg.Path != "" {
			c.hub.unsubscribeSheet(c, msg.Path)
		}

	case "write":
		if msg.Path == "" || msg.Value == nil {
			c.sendError("write requires path and value")
			return
		}
		writeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.hub.eng.WritePoint(writeCtx, msg.Path, model.NewValue(msg.Value)); err != nil {
			c.sendError(err.Error())
		}

	default:
		c.sendError("unknown action: " + msg.Action)
	}
}

func (c *Client) sendError(msg string) {
	b, err := json.Marshal(ErrorMessage{Type: "error", Message: msg})
	if err != nil {
		return
	}
	select {
	case c.send <- b:
	default:
	}
}
