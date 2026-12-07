package client

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
)

// ErrConnectionLost indica que el servidor cerró el canal de tiempo real.
var ErrConnectionLost = errors.New("se perdió la conexión de tiempo real con el servidor")

// Subscription es la conexión TCP por la que llegan los mensajes en tiempo real.
type Subscription struct {
	conn   net.Conn
	closed int32
}

// Subscribe abre la conexión TCP (paquete net), envía el token y espera la confirmación del servidor.
func Subscribe(addr, token string, timeout time.Duration) (*Subscription, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir el canal de tiempo real en %s: %w", addr, err)
	}
	if err := json.NewEncoder(conn).Encode(protocol.Request{Cmd: protocol.CmdSubscribe, Token: token}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("no se pudo enviar la suscripción: %w", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("el servidor no confirmó la suscripción: %w", err)
	}
	var resp protocol.Response
	if err := json.Unmarshal(line, &resp); err != nil || !resp.OK {
		conn.Close()
		if resp.Error != "" {
			return nil, fmt.Errorf("el servidor rechazó la suscripción: %s", resp.Error)
		}
		return nil, errors.New("respuesta inesperada del servidor al suscribirse")
	}
	_ = conn.SetReadDeadline(time.Time{})
	return &Subscription{conn: conn}, nil
}

// Listen pasa a handle cada evento que llega, hasta que la conexión se cierre. Devuelve nil si
// fue el propio cliente quien cerró y ErrConnectionLost en cualquier otro caso.
func (s *Subscription) Listen(handle func(protocol.Response)) error {
	scanner := bufio.NewScanner(s.conn)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		var ev protocol.Response
		if err := json.Unmarshal(scanner.Bytes(), &ev); err != nil {
			continue // una línea ilegible no debe tumbar al cliente
		}
		handle(ev)
	}
	if atomic.LoadInt32(&s.closed) == 1 {
		return nil
	}
	return ErrConnectionLost
}

// Close se despide del servidor y cierra la conexión.
func (s *Subscription) Close() error {
	atomic.StoreInt32(&s.closed, 1)
	_ = json.NewEncoder(s.conn).Encode(protocol.Request{Cmd: protocol.CmdQuit})
	return s.conn.Close()
}
