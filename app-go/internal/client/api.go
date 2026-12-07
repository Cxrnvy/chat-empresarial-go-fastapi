// Package client contiene el cliente del chat: el cliente HTTP (net/http), la suscripción TCP (net)
// y la interfaz de consola.
package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
)

// ErrUnreachable indica que no se pudo hablar con el servidor (caído, dirección mal escrita, sin red).
var ErrUnreachable = errors.New("no se pudo conectar con el servidor")

// APIError es un error que el servidor respondió con un código HTTP de error.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("%s (código %d)", e.Message, e.Status) }

// API es el cliente HTTP del servidor de chat. Guarda el token que entregó el inicio de sesión.
type API struct {
	base  string
	http  *http.Client
	token string
	user  string
}

// NewAPI crea el cliente. server es la dirección del servidor, por ejemplo http://10.10.0.194:8080.
func NewAPI(server string, timeout time.Duration) (*API, error) {
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("la dirección del servidor no es válida: %q (use algo como http://127.0.0.1:8080)", server)
	}
	return &API{base: strings.TrimRight(server, "/"), http: &http.Client{Timeout: timeout}}, nil
}

// LoggedIn indica si ya hay un token guardado.
func (a *API) LoggedIn() bool { return a.token != "" }

// Token devuelve el token actual (lo necesita la suscripción TCP).
func (a *API) Token() string { return a.token }

// User devuelve el usuario con el que se inició sesión.
func (a *API) User() string { return a.user }

// Login inicia sesión (POST /login) y guarda el token.
func (a *API) Login(username, password string) (protocol.LoginResponse, error) {
	var out protocol.LoginResponse
	err := a.call(http.MethodPost, "/login", false, protocol.LoginRequest{Username: username, Password: password}, &out)
	if err != nil {
		return out, err
	}
	a.token, a.user = out.Token, out.Username
	return out, nil
}

// Logout cierra la sesión (POST /logout) y olvida el token.
func (a *API) Logout() error {
	err := a.call(http.MethodPost, "/logout", true, nil, nil)
	a.token, a.user = "", ""
	return err
}

// Who lista las personas conectadas.
func (a *API) Who() ([]string, error) {
	var out protocol.UsersBody
	err := a.call(http.MethodGet, "/who", true, nil, &out)
	return out.Users, err
}

// Rooms lista las salas.
func (a *API) Rooms() ([]models.RoomInfo, error) {
	var out protocol.RoomsBody
	err := a.call(http.MethodGet, "/rooms", true, nil, &out)
	return out.Rooms, err
}

// Join se une a una sala.
func (a *API) Join(room string) error {
	return a.call(http.MethodPost, "/rooms/"+url.PathEscape(room)+"/join", true, nil, nil)
}

// RoomHistory trae los últimos mensajes de una sala.
func (a *API) RoomHistory(room string, limit int) ([]models.Message, error) {
	var out protocol.MessagesBody
	err := a.call(http.MethodGet, "/rooms/"+url.PathEscape(room)+"/messages"+limitQuery(limit), true, nil, &out)
	return out.Messages, err
}

// DirectHistory trae los últimos mensajes directos con otra persona.
func (a *API) DirectHistory(user string, limit int) ([]models.Message, error) {
	var out protocol.MessagesBody
	err := a.call(http.MethodGet, "/direct/"+url.PathEscape(user)+"/messages"+limitQuery(limit), true, nil, &out)
	return out.Messages, err
}

// SendRoom envía un mensaje a una sala.
func (a *API) SendRoom(room, text string) (models.Message, error) {
	var out models.Message
	err := a.call(http.MethodPost, "/rooms/"+url.PathEscape(room)+"/messages", true, protocol.TextRequest{Text: text}, &out)
	return out, err
}

// SendDirect envía un mensaje directo.
func (a *API) SendDirect(user, text string) (models.Message, error) {
	var out models.Message
	err := a.call(http.MethodPost, "/direct/"+url.PathEscape(user)+"/messages", true, protocol.TextRequest{Text: text}, &out)
	return out, err
}

// Edit cambia el texto de un mensaje propio (PUT /messages/{id}).
func (a *API) Edit(id int, text string) (models.Message, error) {
	var out models.Message
	err := a.call(http.MethodPut, "/messages/"+strconv.Itoa(id), true, protocol.TextRequest{Text: text}, &out)
	return out, err
}

// Delete borra un mensaje (DELETE /messages/{id}).
func (a *API) Delete(id int) error {
	return a.call(http.MethodDelete, "/messages/"+strconv.Itoa(id), true, nil, nil)
}

func limitQuery(n int) string {
	if n <= 0 {
		return ""
	}
	return "?limit=" + strconv.Itoa(n)
}

// call arma la solicitud, la envía y deserializa la respuesta. Si el servidor contesta con un
// código de error, lo convierte en *APIError con el mensaje que mandó el servidor.
func (a *API) call(method, path string, auth bool, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("no se pudo armar la solicitud: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, a.base+path, body)
	if err != nil {
		return fmt.Errorf("no se pudo armar la solicitud: %w", err)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth {
		if a.token == "" {
			return models.ErrNotLoggedIn
		}
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w en %s: %v", ErrUnreachable, a.base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	if resp.StatusCode >= 400 {
		var eb protocol.ErrorBody
		if json.Unmarshal(data, &eb) != nil || eb.Error == "" {
			eb.Error = http.StatusText(resp.StatusCode)
		}
		return &APIError{Status: resp.StatusCode, Message: eb.Error}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("la respuesta del servidor no se pudo leer: %w", err)
		}
	}
	return nil
}
