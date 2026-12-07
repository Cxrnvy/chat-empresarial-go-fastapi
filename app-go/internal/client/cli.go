package client

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
)

// printer escribe líneas en la salida desde varias goroutines sin mezclarlas.
type printer struct {
	mu  sync.Mutex
	out io.Writer
}

func (p *printer) println(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fmt.Fprintln(p.out, s)
}

// Session reúne lo que necesita la consola: el cliente HTTP, la dirección del canal TCP y la
// suscripción activa (si ya se inició sesión).
type Session struct {
	api      *API
	pushAddr string
	sub      *Subscription
	p        *printer
}

// Run ejecuta la interfaz de consola. Si user no está vacío, inicia sesión al arrancar con la
// contraseña indicada (o la pide). Funciona igual con teclado o con entrada redirigida.
func Run(api *API, pushAddr string, in io.Reader, out io.Writer, user, password string) error {
	s := &Session{api: api, pushAddr: pushAddr, p: &printer{out: out}}
	defer s.closeSub()

	lines := make(chan string)
	go func() {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	if user != "" {
		if password == "" {
			password = s.askPassword(lines)
		}
		s.login(user, password)
	}

	room := ""
	for line := range lines {
		cmd, err := ParseCommand(line, room)
		if err != nil {
			s.p.println("ERROR: " + err.Error())
			continue
		}
		switch cmd.Action {
		case ActionHelp:
			s.p.println(HelpText)
		case ActionSetRoom:
			room = cmd.Room
			s.p.println("Sala actual: " + room)
		case ActionQuit:
			return s.quit()
		case ActionLogin:
			s.login(cmd.User, s.askPassword(lines))
		default:
			s.execute(cmd)
		}
	}
	return s.quit()
}

// askPassword pide la contraseña leyendo la siguiente línea de la entrada. Limitación conocida: la
// contraseña se ve mientras se escribe, porque no se usan librerías externas para ocultarla.
func (s *Session) askPassword(lines <-chan string) string {
	s.p.println("Contraseña:")
	return <-lines
}

func (s *Session) login(user, password string) {
	if s.api.LoggedIn() {
		s.p.println("ERROR: ya hay una sesión abierta, usa /logout primero")
		return
	}
	resp, err := s.api.Login(user, password)
	if err != nil {
		s.p.println("ERROR: " + describe(err))
		return
	}
	s.p.println(fmt.Sprintf("OK: sesión iniciada como %s (rol %s)", resp.Username, resp.Role))
	sub, err := Subscribe(s.pushAddr, s.api.Token(), 5*time.Second)
	if err != nil {
		s.p.println("AVISO: sin mensajes en tiempo real: " + err.Error())
		return
	}
	s.sub = sub
	go func() {
		err := sub.Listen(func(ev protocol.Response) { s.p.println(FormatEvent(ev)) })
		if err != nil {
			s.p.println("AVISO: " + err.Error())
		}
	}()
}

// execute ejecuta un comando que necesita al servidor y muestra el resultado.
func (s *Session) execute(cmd Command) {
	var result string
	var err error
	switch cmd.Action {
	case ActionLogout:
		s.closeSub() // primero el canal en vivo, para que el cierre del servidor no parezca una caída
		err = s.api.Logout()
		result = "sesión cerrada"
	case ActionRooms:
		rooms, e := s.api.Rooms()
		err, result = e, FormatRooms(rooms)
	case ActionWho:
		users, e := s.api.Who()
		err = e
		result = "Conectados: " + join(users)
	case ActionJoin:
		err = s.api.Join(cmd.Room)
		result = "te uniste a la sala " + cmd.Room
	case ActionSay:
		m, e := s.api.SendRoom(cmd.Room, cmd.Text)
		err, result = e, fmt.Sprintf("mensaje %d enviado a %s", m.ID, m.Room)
	case ActionDM:
		m, e := s.api.SendDirect(cmd.User, cmd.Text)
		err, result = e, fmt.Sprintf("mensaje %d enviado a %s", m.ID, m.To)
	case ActionEdit:
		m, e := s.api.Edit(cmd.ID, cmd.Text)
		err, result = e, fmt.Sprintf("mensaje %d editado", m.ID)
	case ActionDelete:
		err = s.api.Delete(cmd.ID)
		result = fmt.Sprintf("mensaje %d eliminado", cmd.ID)
	case ActionHistory:
		msgs, e := s.api.RoomHistory(cmd.Room, cmd.Limit)
		err, result = e, FormatHistory(msgs)
	case ActionDMHistory:
		msgs, e := s.api.DirectHistory(cmd.User, cmd.Limit)
		err, result = e, FormatHistory(msgs)
	}
	if err != nil {
		s.p.println("ERROR: " + describe(err))
		return
	}
	if cmd.Action == ActionHistory || cmd.Action == ActionDMHistory || cmd.Action == ActionRooms || cmd.Action == ActionWho {
		s.p.println(result)
		return
	}
	s.p.println("OK: " + result)
}

func (s *Session) closeSub() {
	if s.sub != nil {
		_ = s.sub.Close()
		s.sub = nil
	}
}

// quit cierra la sesión si estaba abierta y termina.
func (s *Session) quit() error {
	s.closeSub()
	if s.api.LoggedIn() {
		_ = s.api.Logout()
	}
	return nil
}

// describe da el texto de un error para el usuario.
func describe(err error) string {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Message
	}
	return err.Error()
}

func join(items []string) string {
	out := ""
	for i, it := range items {
		if i > 0 {
			out += ", "
		}
		out += it
	}
	return out
}
