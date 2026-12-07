package handlers

import (
	"encoding/json"
	"net"
	"sync"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
)

const writeTimeout = 5 * time.Second

// connClient es la conexión TCP de una persona suscrita. Varias goroutines pueden escribirle (la
// de su propia conexión y las de las solicitudes HTTP que generan eventos), por eso la escritura
// va protegida con un candado.
type connClient struct {
	conn net.Conn
	mu   sync.Mutex
	enc  *json.Encoder
}

func newConnClient(conn net.Conn) *connClient {
	return &connClient{conn: conn, enc: json.NewEncoder(conn)}
}

// Send escribe un evento como una línea JSON.
func (c *connClient) Send(resp protocol.Response) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	return c.enc.Encode(resp)
}

// Hub lleva el registro de quién está suscrito por TCP, para poder entregarle eventos en tiempo real.
type Hub struct {
	mu      sync.RWMutex
	clients map[string]*connClient
}

// NewHub crea un Hub vacío.
func NewHub() *Hub {
	return &Hub{clients: make(map[string]*connClient)}
}

func (h *Hub) register(username string, c *connClient) {
	h.mu.Lock()
	old := h.clients[username]
	h.clients[username] = c
	h.mu.Unlock()
	if old != nil {
		old.conn.Close() // una persona tiene una sola suscripción: la nueva reemplaza a la anterior
	}
}

// unregister solo borra la entrada si todavía pertenece a esa conexión.
func (h *Hub) unregister(username string, c *connClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[username] == c {
		delete(h.clients, username)
	}
}

// Disconnect cierra la suscripción de una persona (por ejemplo, cuando cierra sesión).
func (h *Hub) Disconnect(username string) {
	h.mu.Lock()
	c := h.clients[username]
	delete(h.clients, username)
	h.mu.Unlock()
	if c != nil {
		c.conn.Close()
	}
}

// Deliver envía el evento a las personas indicadas que estén suscritas y devuelve cuántas lo recibieron.
func (h *Hub) Deliver(usernames []string, event protocol.Response) int {
	h.mu.RLock()
	targets := make([]*connClient, 0, len(usernames))
	for _, name := range usernames {
		if c, ok := h.clients[name]; ok {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	delivered := 0
	for _, c := range targets {
		if err := c.Send(event); err == nil {
			delivered++
		}
	}
	return delivered
}
