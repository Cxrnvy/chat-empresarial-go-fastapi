// Package handlers atiende el canal TCP del servidor (paquete net). Ese canal solo sirve para
// entregar mensajes en tiempo real: la persona se suscribe mostrando su token y desde ese momento
// recibe eventos. Todo lo demás (iniciar sesión, enviar, consultar) ocurre por HTTP en httpapi.
package handlers

import (
	"bufio"
	"context"
	"encoding/json"
	"log"
	"net"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/authclient"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/services"
)

const (
	maxLineBytes     = 8 * 1024
	subscribeTimeout = 10 * time.Second // tiempo para enviar la suscripción tras conectar
	validateTimeout  = 5 * time.Second
)

// TokenValidator pregunta a quién pertenece un token. authclient.Client lo implementa.
type TokenValidator interface {
	Validate(ctx context.Context, token string) (authclient.Identity, error)
}

// Handler atiende las conexiones TCP de suscripción.
type Handler struct {
	svc    *services.ChatService
	hub    *Hub
	auth   TokenValidator
	logger *log.Logger
}

// NewHandler crea un Handler con su propio Hub. Si logger es nil, usa el logger estándar.
func NewHandler(svc *services.ChatService, auth TokenValidator, logger *log.Logger) *Handler {
	if logger == nil {
		logger = log.Default()
	}
	return &Handler{svc: svc, hub: NewHub(), auth: auth, logger: logger}
}

// Hub devuelve el Hub, que la API HTTP usa para publicar eventos.
func (h *Handler) Hub() *Hub { return h.hub }

// ServeConn atiende una conexión hasta que la persona se va. Se ejecuta en su propia goroutine.
func (h *Handler) ServeConn(conn net.Conn) {
	defer conn.Close()
	client := newConnClient(conn)
	remote := conn.RemoteAddr().String()
	h.event("conexion_tcp", "-", remote, "abierta", "")
	defer h.event("conexion_tcp", "-", remote, "cerrada", "")

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, 1024), maxLineBytes)

	// La primera línea tiene que ser la suscripción, y llega con un plazo.
	_ = conn.SetReadDeadline(time.Now().Add(subscribeTimeout))
	if !scanner.Scan() {
		h.event("suscripcion", "-", remote, "rechazada", "no llegó la suscripción a tiempo")
		return
	}
	var req protocol.Request
	if err := json.Unmarshal(scanner.Bytes(), &req); err != nil || req.Cmd != protocol.CmdSubscribe || req.Token == "" {
		h.event("suscripcion", "-", remote, "rechazada", "solicitud mal formada")
		_ = client.Send(protocol.Response{Type: protocol.TypeResponse, Cmd: protocol.CmdSubscribe, Error: "se esperaba {\"cmd\":\"subscribe\",\"token\":\"...\"}"})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), validateTimeout)
	id, err := h.auth.Validate(ctx, req.Token)
	cancel()
	if err == nil {
		_, err = h.svc.EnsureSession(id.Username, remote)
	}
	if err != nil {
		h.event("suscripcion", "-", remote, "rechazada", err.Error())
		_ = client.Send(protocol.Response{Type: protocol.TypeResponse, Cmd: protocol.CmdSubscribe, Error: err.Error()})
		return
	}
	h.hub.register(id.Username, client)
	defer h.hub.unregister(id.Username, client)
	h.event("suscripcion", id.Username, remote, "ok", "")
	if err := client.Send(protocol.Response{Type: protocol.TypeResponse, OK: true, Cmd: protocol.CmdSubscribe, Info: "suscrito como " + id.Username}); err != nil {
		return
	}

	// Una vez suscrita, la conexión puede quedar abierta sin enviar nada.
	_ = conn.SetReadDeadline(time.Time{})
	for scanner.Scan() {
		var msg protocol.Request
		if json.Unmarshal(scanner.Bytes(), &msg) == nil && msg.Cmd == protocol.CmdQuit {
			return
		}
		_ = client.Send(protocol.Response{Type: protocol.TypeResponse, Error: "por este canal solo se reciben mensajes; usa la API HTTP para enviarlos"})
	}
}

// event escribe una línea de registro. Nunca incluye tokens ni texto de mensajes.
func (h *Handler) event(name, user, remote, result, detail string) {
	if detail != "" {
		h.logger.Printf("evento=%s usuario=%q origen=%s resultado=%s detalle=%q", name, user, remote, result, detail)
		return
	}
	h.logger.Printf("evento=%s usuario=%q origen=%s resultado=%s", name, user, remote, result)
}
