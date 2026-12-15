// Package httpapi expone el chat por HTTP con net/http. Es la puerta de entrada del servidor:
// valida el token con FastAPI, traduce cada solicitud a una llamada al servicio de negocio y
// convierte los errores de dominio en códigos de estado HTTP.
package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/authclient"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/services"
)

const maxBodyBytes = 8 * 1024 // un mensaje de 1000 caracteres cabe de sobra

// web guarda la interfaz gráfica (una sola página HTML) dentro del propio binario del servidor,
// así se abre en el navegador con la misma dirección y puerto de la API.
//
//go:embed web
var webFiles embed.FS

func init() {
	// El navegador exige el tipo correcto para cargar la fuente con "nosniff".
	_ = mime.AddExtensionType(".woff2", "font/woff2")
}

// TokenAuth es lo que la API necesita del servicio de autenticación. Es una interfaz porque así
// las pruebas pueden usar un servicio falso, y porque el servidor no debería depender de cómo se
// llama a FastAPI. authclient.Client es la implementación real.
type TokenAuth interface {
	Login(ctx context.Context, username, password string) (authclient.Token, error)
	Validate(ctx context.Context, token string) (authclient.Identity, error)
	Logout(ctx context.Context, token string) error
}

// Publisher entrega eventos en tiempo real a quienes están conectados por TCP. La implementa
// handlers.Hub.
type Publisher interface {
	Deliver(usernames []string, event protocol.Response) int
	Disconnect(username string)
}

// API reúne las dependencias de los endpoints.
type API struct {
	svc    *services.ChatService
	auth   TokenAuth
	pub    Publisher
	logger *log.Logger
}

// New crea la API. Si logger es nil usa el logger estándar.
func New(svc *services.ChatService, auth TokenAuth, pub Publisher, logger *log.Logger) *API {
	if logger == nil {
		logger = log.Default()
	}
	return &API{svc: svc, auth: auth, pub: pub, logger: logger}
}

// Handler arma las rutas. Los patrones con método ("GET /rooms") exigen Go 1.22 o superior; si
// llega otro método a una ruta existente, el propio ServeMux responde 405.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", a.health)
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /logout", a.protected(a.logout))
	mux.HandleFunc("GET /who", a.protected(a.who))
	mux.HandleFunc("GET /rooms", a.protected(a.rooms))
	mux.HandleFunc("POST /rooms/{room}/join", a.protected(a.join))
	mux.HandleFunc("GET /rooms/{room}/messages", a.protected(a.roomHistory))
	mux.HandleFunc("POST /rooms/{room}/messages", a.protected(a.sendRoom))
	mux.HandleFunc("GET /direct/{user}/messages", a.protected(a.directHistory))
	mux.HandleFunc("POST /direct/{user}/messages", a.protected(a.sendDirect))
	mux.HandleFunc("PUT /messages/{id}", a.protected(a.editMessage))
	mux.HandleFunc("DELETE /messages/{id}", a.protected(a.deleteMessage))
	// Interfaz gráfica: cualquier otra ruta GET devuelve la página. No lleva datos de nadie; los datos
	// se piden a la API con el token de quien inició sesión.
	if site, err := fs.Sub(webFiles, "web"); err == nil {
		files := http.FileServer(http.FS(site))
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'")
			files.ServeHTTP(w, r)
		})
		// Logo y fuentes de la interfaz, todo dentro del binario (no se pide nada a internet). Solo se
		// sirven archivos concretos: una ruta que termina en "/" no lista la carpeta.
		mux.HandleFunc("GET /assets/{file...}", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			files.ServeHTTP(w, r)
		})
	}
	return mux
}

// caller es la persona autenticada que hizo la solicitud.
type caller struct {
	identity authclient.Identity
	token    string
	remote   string
}

// protected envuelve un endpoint que exige token. Lee el encabezado Authorization, le pregunta a
// FastAPI quién es y se asegura de que exista su sesión en el chat antes de llamar al endpoint.
func (a *API) protected(next func(http.ResponseWriter, *http.Request, caller)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			a.fail(w, r, "-", authclient.ErrInvalidToken)
			return
		}
		id, err := a.auth.Validate(r.Context(), token)
		if err != nil {
			a.fail(w, r, "-", err)
			return
		}
		// Si el servidor del chat se reinició pero el token sigue vigente en FastAPI, la sesión del chat se rearma.
		if _, err := a.svc.EnsureSession(id.Username, r.RemoteAddr); err != nil {
			a.fail(w, r, id.Username, err)
			return
		}
		next(w, r, caller{identity: id, token: token, remote: r.RemoteAddr})
	}
}

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const prefix = "bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, protocol.InfoBody{Info: "ok"})
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var in protocol.LoginRequest
	if !a.decode(w, r, &in) {
		return
	}
	if in.Username == "" || in.Password == "" {
		a.fail(w, r, "-", fmt.Errorf("%w: faltan el usuario o la contraseña", models.ErrInvalidRequest))
		return
	}
	tok, err := a.auth.Login(r.Context(), in.Username, in.Password)
	if err != nil {
		a.fail(w, r, in.Username, err)
		return
	}
	if _, err := a.svc.EnsureSession(in.Username, r.RemoteAddr); err != nil {
		// La contraseña era correcta pero la persona no existe en el directorio del chat: se cierra el token recién emitido.
		_ = a.auth.Logout(r.Context(), tok.Value)
		a.fail(w, r, in.Username, err)
		return
	}
	a.event("login", in.Username, r.RemoteAddr, "ok", "")
	writeJSON(w, http.StatusOK, protocol.LoginResponse{Token: tok.Value, ExpiresIn: tok.ExpiresIn, Username: in.Username, Role: tok.Role})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request, c caller) {
	_ = a.svc.Logout(c.identity.Username)
	a.pub.Disconnect(c.identity.Username)
	if err := a.auth.Logout(r.Context(), c.token); err != nil && !errors.Is(err, authclient.ErrInvalidToken) {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	a.event("logout", c.identity.Username, c.remote, "ok", "")
	writeJSON(w, http.StatusOK, protocol.InfoBody{Info: "sesión cerrada"})
}

func (a *API) who(w http.ResponseWriter, _ *http.Request, _ caller) {
	writeJSON(w, http.StatusOK, protocol.UsersBody{Users: a.svc.OnlineUsers()})
}

func (a *API) rooms(w http.ResponseWriter, r *http.Request, c caller) {
	rooms, err := a.svc.ListRooms(c.identity.Username)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.RoomsBody{Rooms: rooms})
}

func (a *API) join(w http.ResponseWriter, r *http.Request, c caller) {
	room := r.PathValue("room")
	if err := a.svc.JoinRoom(c.identity.Username, room); err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	a.event("join", c.identity.Username, c.remote, "ok", "sala="+room)
	writeJSON(w, http.StatusOK, protocol.InfoBody{Info: "te uniste a la sala " + room})
}

func (a *API) roomHistory(w http.ResponseWriter, r *http.Request, c caller) {
	msgs, err := a.svc.RoomHistory(c.identity.Username, r.PathValue("room"), limitParam(r))
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.MessagesBody{Messages: nonNil(msgs)})
}

func (a *API) directHistory(w http.ResponseWriter, r *http.Request, c caller) {
	msgs, err := a.svc.DirectHistory(c.identity.Username, r.PathValue("user"), limitParam(r))
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	writeJSON(w, http.StatusOK, protocol.MessagesBody{Messages: nonNil(msgs)})
}

func (a *API) sendRoom(w http.ResponseWriter, r *http.Request, c caller) {
	var in protocol.TextRequest
	if !a.decode(w, r, &in) {
		return
	}
	msg, members, err := a.svc.SendToRoom(c.identity.Username, r.PathValue("room"), in.Text)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	n := a.pub.Deliver(members, protocol.Response{Type: protocol.TypeMessage, OK: true, Message: &msg})
	a.event("mensaje", c.identity.Username, c.remote, "ok", fmt.Sprintf("sala=%s id=%d entregado_a=%d", msg.Room, msg.ID, n))
	writeJSON(w, http.StatusCreated, msg)
}

func (a *API) sendDirect(w http.ResponseWriter, r *http.Request, c caller) {
	var in protocol.TextRequest
	if !a.decode(w, r, &in) {
		return
	}
	msg, err := a.svc.SendDirect(c.identity.Username, r.PathValue("user"), in.Text)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	n := a.pub.Deliver([]string{msg.From, msg.To}, protocol.Response{Type: protocol.TypeMessage, OK: true, Message: &msg})
	a.event("mensaje", c.identity.Username, c.remote, "ok", fmt.Sprintf("directo id=%d entregado_a=%d", msg.ID, n))
	writeJSON(w, http.StatusCreated, msg)
}

func (a *API) editMessage(w http.ResponseWriter, r *http.Request, c caller) {
	id, err := messageID(r)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	var in protocol.TextRequest
	if !a.decode(w, r, &in) {
		return
	}
	msg, who, err := a.svc.EditMessage(c.identity.Username, id, in.Text)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	a.pub.Deliver(who, protocol.Response{Type: protocol.TypeUpdated, OK: true, Message: &msg})
	a.event("editar", c.identity.Username, c.remote, "ok", fmt.Sprintf("id=%d", id))
	writeJSON(w, http.StatusOK, msg)
}

func (a *API) deleteMessage(w http.ResponseWriter, r *http.Request, c caller) {
	id, err := messageID(r)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	msg, who, err := a.svc.DeleteMessage(c.identity.Username, c.identity.IsAdmin(), id)
	if err != nil {
		a.fail(w, r, c.identity.Username, err)
		return
	}
	gone := models.Message{ID: msg.ID, Room: msg.Room, To: msg.To, From: msg.From}
	a.pub.Deliver(who, protocol.Response{Type: protocol.TypeDeleted, OK: true, Message: &gone})
	a.event("borrar", c.identity.Username, c.remote, "ok", fmt.Sprintf("id=%d", id))
	w.WriteHeader(http.StatusNoContent)
}

// ---- utilidades ----

// decode lee el cuerpo JSON con un tamaño máximo y rechaza campos desconocidos. Si falla, ya
// respondió el error y devuelve false.
func (a *API) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		a.fail(w, r, "-", fmt.Errorf("%w: el cuerpo no es un JSON válido", models.ErrInvalidRequest))
		return false
	}
	return true
}

func messageID(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: el identificador del mensaje debe ser un número positivo", models.ErrInvalidRequest)
	}
	return id, nil
}

func limitParam(r *http.Request) int {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return n // 0 o inválido: el servicio aplica el valor por defecto
}

func nonNil(m []models.Message) []models.Message {
	if m == nil {
		return []models.Message{}
	}
	return m
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// statusFor traduce un error a un código HTTP. Los errores conocidos se muestran tal cual; los
// internos (un fallo de disco, por ejemplo) se registran con detalle pero al cliente le llega un
// mensaje genérico, para no filtrar rutas ni datos del servidor.
func statusFor(err error) (int, string) {
	switch {
	case errors.Is(err, authclient.ErrInvalidCredentials), errors.Is(err, authclient.ErrInvalidToken), errors.Is(err, models.ErrNotLoggedIn):
		return http.StatusUnauthorized, err.Error()
	case errors.Is(err, authclient.ErrUnavailable):
		return http.StatusServiceUnavailable, authclient.ErrUnavailable.Error()
	case errors.Is(err, models.ErrNotMember), errors.Is(err, models.ErrNotAuthor), errors.Is(err, models.ErrInactiveUser):
		return http.StatusForbidden, err.Error()
	case errors.Is(err, models.ErrUnknownUser), errors.Is(err, models.ErrUnknownRoom), errors.Is(err, models.ErrMessageNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, models.ErrEmptyMessage), errors.Is(err, models.ErrMessageTooLong), errors.Is(err, models.ErrInvalidUsername),
		errors.Is(err, models.ErrInvalidRoom), errors.Is(err, models.ErrSelfMessage), errors.Is(err, models.ErrInvalidRequest):
		return http.StatusBadRequest, err.Error()
	default:
		return http.StatusInternalServerError, "no se pudo procesar la solicitud (error interno del servidor)"
	}
}

func (a *API) fail(w http.ResponseWriter, r *http.Request, user string, err error) {
	status, msg := statusFor(err)
	result := "rechazado"
	if status >= 500 && status != http.StatusServiceUnavailable {
		result = "error_interno"
	}
	if status == http.StatusServiceUnavailable {
		result = "fastapi_no_disponible"
	}
	a.event(r.Method+" "+r.URL.Path, user, r.RemoteAddr, result, fmt.Sprintf("%d: %v", status, err))
	writeJSON(w, status, protocol.ErrorBody{Error: msg})
}

// event escribe una línea de registro. Nunca incluye el texto de los mensajes, contraseñas ni tokens.
func (a *API) event(name, user, remote, result, detail string) {
	if user == "" {
		user = "-"
	}
	if detail != "" {
		a.logger.Printf("evento=%q usuario=%q origen=%s resultado=%s detalle=%q", name, user, remote, result, detail)
		return
	}
	a.logger.Printf("evento=%q usuario=%q origen=%s resultado=%s", name, user, remote, result)
}
