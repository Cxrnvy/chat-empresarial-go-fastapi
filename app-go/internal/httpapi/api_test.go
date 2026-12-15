package httpapi_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/authclient"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/handlers"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/httpapi"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/services"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/storage"
)

// fakeAuth hace el papel de FastAPI: conoce tres usuarios y puede "caerse".
type fakeAuth struct {
	down    bool
	revoked map[string]bool
}

var passwords = map[string]string{"cesar": "pass-cesar-123", "ariel": "pass-ariel-123", "jorge": "pass-jorge-123", "lucia": "pass-lucia-123", "intruso": "pass-intruso-12"}

func (f *fakeAuth) Login(_ context.Context, u, p string) (authclient.Token, error) {
	if f.down {
		return authclient.Token{}, authclient.ErrUnavailable
	}
	if passwords[u] == "" || passwords[u] != p {
		return authclient.Token{}, authclient.ErrInvalidCredentials
	}
	role := "user"
	if u == "cesar" {
		role = "admin"
	}
	return authclient.Token{Value: "tok-" + u, ExpiresIn: 28800, Role: role}, nil
}

func (f *fakeAuth) Validate(_ context.Context, token string) (authclient.Identity, error) {
	if f.down {
		return authclient.Identity{}, authclient.ErrUnavailable
	}
	u := strings.TrimPrefix(token, "tok-")
	if !strings.HasPrefix(token, "tok-") || passwords[u] == "" || f.revoked[token] {
		return authclient.Identity{}, authclient.ErrInvalidToken
	}
	role := "user"
	if u == "cesar" {
		role = "admin"
	}
	return authclient.Identity{Username: u, Role: role}, nil
}

func (f *fakeAuth) Logout(_ context.Context, token string) error {
	if f.down {
		return authclient.ErrUnavailable
	}
	f.revoked[token] = true
	return nil
}

type env struct {
	url      string
	pushAddr string
	auth     *fakeAuth
	logs     *bytes.Buffer
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"users.json": `[{"username":"cesar","role":"admin","active":true},{"username":"ariel","role":"user","active":true},
			{"username":"jorge","role":"user","active":true},{"username":"lucia","role":"user","active":false}]`,
		"rooms.json": `[{"name":"general","members":["cesar","ariel","jorge"]},{"name":"proyectos","members":["cesar","ariel"]}]`,
	}
	for n, c := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := services.NewChatService(store, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	auth := &fakeAuth{revoked: map[string]bool{}}
	logs := &bytes.Buffer{}
	logger := log.New(logs, "", 0)
	push := handlers.NewHandler(svc, auth, logger)
	srv := httptest.NewServer(httpapi.New(svc, auth, push.Hub(), logger).Handler())
	t.Cleanup(srv.Close)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go push.ServeConn(c)
		}
	}()
	return &env{url: srv.URL, pushAddr: ln.Addr().String(), auth: auth, logs: logs}
}

// do envía una solicitud HTTP y devuelve el código y el cuerpo ya leído.
func (e *env) do(t *testing.T, method, path, token string, body any) (int, string) {
	t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		r = bytes.NewReader(raw)
	}
	req, _ := http.NewRequest(method, e.url+path, r)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func (e *env) login(t *testing.T, user string) string {
	t.Helper()
	code, body := e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: user, Password: passwords[user]})
	if code != 200 {
		t.Fatalf("login de %s: %d %s", user, code, body)
	}
	var out protocol.LoginResponse
	_ = json.Unmarshal([]byte(body), &out)
	return out.Token
}

func expect(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: código %d, se esperaba %d", what, got, want)
	}
}

func TestLoginAndProtectedAccess(t *testing.T) {
	e := setup(t)

	code, body := e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "ariel", Password: "pass-ariel-123"})
	expect(t, "login válido", code, 200)
	var lr protocol.LoginResponse
	_ = json.Unmarshal([]byte(body), &lr)
	if lr.Token == "" || lr.Username != "ariel" || lr.Role != "user" || lr.ExpiresIn != 28800 {
		t.Fatalf("respuesta de login inesperada: %+v", lr)
	}

	code, _ = e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "ariel", Password: "mala"})
	expect(t, "contraseña incorrecta", code, 401)
	code, _ = e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "ariel"})
	expect(t, "login sin contraseña", code, 400)
	code, _ = e.do(t, "POST", "/login", "", `{"username":"ariel","password":"x","extra":1}`)
	expect(t, "campos desconocidos", code, 400)
	code, _ = e.do(t, "POST", "/login", "", "no es json")
	expect(t, "json inválido", code, 400)

	// Recursos protegidos sin token, con token falso y con token válido.
	code, _ = e.do(t, "GET", "/rooms", "", nil)
	expect(t, "sin token", code, 401)
	code, _ = e.do(t, "GET", "/rooms", "tok-falso", nil)
	expect(t, "token falso", code, 401)
	code, body = e.do(t, "GET", "/rooms", lr.Token, nil)
	expect(t, "token válido", code, 200)
	if !strings.Contains(body, `"general"`) {
		t.Fatalf("la lista de salas no trae general: %s", body)
	}
	code, _ = e.do(t, "GET", "/health", "", nil)
	expect(t, "health sin token", code, 200)
}

func TestAccountNotInChatDirectory(t *testing.T) {
	e := setup(t)
	// "intruso" existe en FastAPI pero no en users.json.
	code, _ := e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "intruso", Password: passwords["intruso"]})
	expect(t, "usuario fuera del directorio", code, 404)
	if !e.auth.revoked["tok-intruso"] {
		t.Fatal("el token recién emitido debe revocarse si la persona no está en el chat")
	}
	// "lucia" está desactivada en el chat.
	code, _ = e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "lucia", Password: passwords["lucia"]})
	expect(t, "cuenta desactivada", code, 403)
}

func TestFastAPIUnavailable(t *testing.T) {
	e := setup(t)
	tok := e.login(t, "ariel")
	e.auth.down = true
	code, body := e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "ariel", Password: "pass-ariel-123"})
	expect(t, "login con FastAPI caído", code, 503)
	if !strings.Contains(body, "no está disponible") {
		t.Fatalf("mensaje poco claro: %s", body)
	}
	code, _ = e.do(t, "GET", "/rooms", tok, nil)
	expect(t, "recurso protegido con FastAPI caído", code, 503)
	code, _ = e.do(t, "GET", "/health", "", nil)
	expect(t, "el servidor de chat sigue vivo", code, 200)
}

func TestRoomsMessagesAndValidation(t *testing.T) {
	e := setup(t)
	ariel, jorge := e.login(t, "ariel"), e.login(t, "jorge")

	code, body := e.do(t, "POST", "/rooms/general/messages", ariel, protocol.TextRequest{Text: "hola equipo"})
	expect(t, "enviar a sala", code, 201)
	var m models.Message
	_ = json.Unmarshal([]byte(body), &m)
	if m.ID != 1 || m.From != "ariel" || m.Text != "hola equipo" {
		t.Fatalf("mensaje guardado inesperado: %+v", m)
	}
	code, _ = e.do(t, "POST", "/rooms/general/messages", ariel, protocol.TextRequest{Text: "   "})
	expect(t, "mensaje vacío", code, 400)
	code, _ = e.do(t, "POST", "/rooms/general/messages", ariel, protocol.TextRequest{Text: strings.Repeat("a", 1001)})
	expect(t, "mensaje demasiado largo", code, 400)
	code, _ = e.do(t, "POST", "/rooms/inexistente/messages", ariel, protocol.TextRequest{Text: "x"})
	expect(t, "sala inexistente", code, 404)
	code, _ = e.do(t, "POST", "/rooms/proyectos/messages", jorge, protocol.TextRequest{Text: "x"})
	expect(t, "no miembro", code, 403)
	code, _ = e.do(t, "GET", "/rooms/proyectos/messages", jorge, nil)
	expect(t, "historial sin ser miembro", code, 403)
	code, _ = e.do(t, "POST", "/rooms/proyectos/join", jorge, nil)
	expect(t, "unirse", code, 200)
	code, _ = e.do(t, "POST", "/rooms/proyectos/messages", jorge, protocol.TextRequest{Text: "ya estoy"})
	expect(t, "enviar tras unirse", code, 201)

	code, body = e.do(t, "GET", "/rooms/general/messages?limit=5", jorge, nil)
	expect(t, "historial", code, 200)
	var hb protocol.MessagesBody
	_ = json.Unmarshal([]byte(body), &hb)
	if len(hb.Messages) != 1 || hb.Messages[0].Text != "hola equipo" {
		t.Fatalf("historial inesperado: %s", body)
	}
	code, body = e.do(t, "GET", "/rooms/proyectos/messages", ariel, nil)
	if code != 200 || !strings.Contains(body, "ya estoy") {
		t.Fatalf("historial de proyectos: %d %s", code, body)
	}
	// Métodos no permitidos y rutas desconocidas.
	code, _ = e.do(t, "PATCH", "/rooms", ariel, nil)
	expect(t, "método no permitido", code, 405)
	code, _ = e.do(t, "GET", "/nada", ariel, nil)
	expect(t, "ruta desconocida", code, 404)
}

func TestDirectMessages(t *testing.T) {
	e := setup(t)
	ariel, jorge := e.login(t, "ariel"), e.login(t, "jorge")
	code, _ := e.do(t, "POST", "/direct/jorge/messages", ariel, protocol.TextRequest{Text: "privado"})
	expect(t, "mensaje directo", code, 201)
	code, _ = e.do(t, "POST", "/direct/ariel/messages", ariel, protocol.TextRequest{Text: "yo"})
	expect(t, "mensaje a uno mismo", code, 400)
	code, _ = e.do(t, "POST", "/direct/nadie/messages", ariel, protocol.TextRequest{Text: "x"})
	expect(t, "destinatario inexistente", code, 404)
	code, body := e.do(t, "GET", "/direct/ariel/messages", jorge, nil)
	if code != 200 || !strings.Contains(body, "privado") {
		t.Fatalf("historial directo: %d %s", code, body)
	}
}

func TestEditAndDeleteRules(t *testing.T) {
	e := setup(t)
	ariel, jorge, cesar := e.login(t, "ariel"), e.login(t, "jorge"), e.login(t, "cesar")
	_, body := e.do(t, "POST", "/rooms/general/messages", ariel, protocol.TextRequest{Text: "original"})
	var m models.Message
	_ = json.Unmarshal([]byte(body), &m)

	code, _ := e.do(t, "PUT", "/messages/1", jorge, protocol.TextRequest{Text: "robado"})
	expect(t, "editar mensaje ajeno", code, 403)
	code, body = e.do(t, "PUT", "/messages/1", ariel, protocol.TextRequest{Text: "corregido"})
	expect(t, "editar mensaje propio", code, 200)
	_ = json.Unmarshal([]byte(body), &m)
	if m.Text != "corregido" || !m.Edited {
		t.Fatalf("mensaje editado inesperado: %+v", m)
	}
	code, _ = e.do(t, "PUT", "/messages/1", ariel, protocol.TextRequest{Text: ""})
	expect(t, "editar con texto vacío", code, 400)
	code, _ = e.do(t, "PUT", "/messages/abc", ariel, protocol.TextRequest{Text: "x"})
	expect(t, "id no numérico", code, 400)
	code, _ = e.do(t, "PUT", "/messages/77", ariel, protocol.TextRequest{Text: "x"})
	expect(t, "id inexistente", code, 404)

	code, _ = e.do(t, "DELETE", "/messages/1", jorge, nil)
	expect(t, "borrar mensaje ajeno siendo usuario", code, 403)
	code, _ = e.do(t, "DELETE", "/messages/1", cesar, nil)
	expect(t, "el administrador borra mensaje ajeno", code, 204)
	code, _ = e.do(t, "DELETE", "/messages/1", ariel, nil)
	expect(t, "borrar dos veces", code, 404)
	_, body = e.do(t, "GET", "/rooms/general/messages", ariel, nil)
	if strings.Contains(body, "corregido") {
		t.Fatalf("el mensaje borrado sigue en el historial: %s", body)
	}
}

func TestLogoutRevokesAccess(t *testing.T) {
	e := setup(t)
	tok := e.login(t, "ariel")
	code, _ := e.do(t, "POST", "/logout", tok, nil)
	expect(t, "logout", code, 200)
	code, _ = e.do(t, "GET", "/rooms", tok, nil)
	expect(t, "token usado después del logout", code, 401)
}

func TestLogsDoNotLeakSecrets(t *testing.T) {
	e := setup(t)
	tok := e.login(t, "ariel")
	e.do(t, "POST", "/rooms/general/messages", tok, protocol.TextRequest{Text: "texto-secreto-del-mensaje"})
	e.do(t, "POST", "/login", "", protocol.LoginRequest{Username: "ariel", Password: "contraseña-incorrecta-xyz"})
	out := e.logs.String()
	for _, secret := range []string{"texto-secreto-del-mensaje", "contraseña-incorrecta-xyz", "pass-ariel-123", tok} {
		if strings.Contains(out, secret) {
			t.Fatalf("el registro contiene un dato sensible: %q", secret)
		}
	}
}

// subscribe abre el canal TCP y devuelve un lector de eventos.
func subscribe(t *testing.T, e *env, token string) (*bufio.Scanner, net.Conn) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", e.pushAddr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	json.NewEncoder(conn).Encode(protocol.Request{Cmd: protocol.CmdSubscribe, Token: token})
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	return bufio.NewScanner(conn), conn
}

func nextEvent(t *testing.T, sc *bufio.Scanner) protocol.Response {
	t.Helper()
	if !sc.Scan() {
		t.Fatalf("no llegó ningún evento: %v", sc.Err())
	}
	var ev protocol.Response
	if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
		t.Fatal(err)
	}
	return ev
}

func TestRealTimeDeliveryOverTCP(t *testing.T) {
	e := setup(t)
	ariel, jorge := e.login(t, "ariel"), e.login(t, "jorge")

	sc, _ := subscribe(t, e, jorge)
	if ev := nextEvent(t, sc); !ev.OK || ev.Cmd != protocol.CmdSubscribe {
		t.Fatalf("la suscripción debía confirmarse: %+v", ev)
	}

	e.do(t, "POST", "/rooms/general/messages", ariel, protocol.TextRequest{Text: "en vivo"})
	ev := nextEvent(t, sc)
	if ev.Type != protocol.TypeMessage || ev.Message == nil || ev.Message.Text != "en vivo" {
		t.Fatalf("mensaje en tiempo real inesperado: %+v", ev)
	}
	e.do(t, "PUT", "/messages/1", ariel, protocol.TextRequest{Text: "en vivo editado"})
	if ev := nextEvent(t, sc); ev.Type != protocol.TypeUpdated || ev.Message.Text != "en vivo editado" {
		t.Fatalf("evento de edición inesperado: %+v", ev)
	}
	e.do(t, "DELETE", "/messages/1", ariel, nil)
	if ev := nextEvent(t, sc); ev.Type != protocol.TypeDeleted || ev.Message.ID != 1 {
		t.Fatalf("evento de borrado inesperado: %+v", ev)
	}
	// Un mensaje en una sala donde jorge no es miembro no debe llegarle.
	e.do(t, "POST", "/rooms/proyectos/messages", ariel, protocol.TextRequest{Text: "solo proyectos"})
	e.do(t, "POST", "/direct/jorge/messages", ariel, protocol.TextRequest{Text: "para ti"})
	if ev := nextEvent(t, sc); ev.Message == nil || ev.Message.Text != "para ti" {
		t.Fatalf("jorge solo debía recibir el directo: %+v", ev)
	}
}

func TestTCPSubscriptionRejectsBadToken(t *testing.T) {
	e := setup(t)
	sc, conn := subscribe(t, e, "tok-falso")
	ev := nextEvent(t, sc)
	if ev.OK || ev.Error == "" {
		t.Fatalf("un token falso no debe poder suscribirse: %+v", ev)
	}
	if sc.Scan() {
		t.Fatal("el servidor debía cerrar la conexión")
	}
	conn.Close()

	// Texto que no es una suscripción.
	c2, err := net.Dial("tcp", e.pushAddr)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	c2.Write([]byte("hola\n"))
	_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
	line, _ := bufio.NewReader(c2).ReadString('\n')
	if !strings.Contains(line, "subscribe") {
		t.Fatalf("respuesta a una línea inválida: %q", line)
	}
}

func TestLogoutClosesTCPChannel(t *testing.T) {
	e := setup(t)
	tok := e.login(t, "ariel")
	sc, _ := subscribe(t, e, tok)
	nextEvent(t, sc)
	e.do(t, "POST", "/logout", tok, nil)
	if sc.Scan() {
		t.Fatalf("el canal TCP debía cerrarse al hacer logout: %s", sc.Text())
	}
}

// La interfaz gráfica se sirve en "/" sin pedir token, pero no abre ninguna ruta de la API ni
// responde en rutas inexistentes.
func TestWebInterface(t *testing.T) {
	e := setup(t)

	code, body := e.do(t, "GET", "/", "", nil)
	expect(t, "la página de inicio se sirve", code, 200)
	if !strings.Contains(body, "Chat empresarial") || !strings.Contains(body, "/login") {
		t.Fatal("la página no parece la interfaz del chat")
	}
	code, _ = e.do(t, "GET", "/no-existe", "", nil)
	expect(t, "una ruta inexistente sigue en 404", code, 404)
	code, _ = e.do(t, "GET", "/rooms", "", nil)
	expect(t, "la API sigue exigiendo token", code, 401)

	// Logo y fuentes se sirven desde el binario, pero la carpeta no se lista.
	code, _ = e.do(t, "GET", "/assets/caj-mark.png", "", nil)
	expect(t, "el logo se sirve", code, 200)
	code, _ = e.do(t, "GET", "/assets/fonts/inter-latin-400-normal.woff2", "", nil)
	expect(t, "las fuentes se sirven", code, 200)
	code, _ = e.do(t, "GET", "/assets/", "", nil)
	expect(t, "no se lista la carpeta de assets", code, 404)
	code, _ = e.do(t, "GET", "/assets/no-existe.png", "", nil)
	expect(t, "un asset inexistente da 404", code, 404)
}
