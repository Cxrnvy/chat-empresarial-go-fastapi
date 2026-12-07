package client_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/authclient"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/client"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/handlers"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/httpapi"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/services"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/storage"
)

// stubAuth acepta un par de usuarios; el token es "tok-<usuario>".
type stubAuth struct{}

func (stubAuth) Login(_ context.Context, u, p string) (authclient.Token, error) {
	if (u == "ariel" || u == "jorge") && p == "clave-"+u {
		return authclient.Token{Value: "tok-" + u, ExpiresIn: 100, Role: "user"}, nil
	}
	return authclient.Token{}, authclient.ErrInvalidCredentials
}
func (stubAuth) Validate(_ context.Context, t string) (authclient.Identity, error) {
	if t == "tok-ariel" || t == "tok-jorge" {
		return authclient.Identity{Username: strings.TrimPrefix(t, "tok-"), Role: "user"}, nil
	}
	return authclient.Identity{}, authclient.ErrInvalidToken
}
func (stubAuth) Logout(context.Context, string) error { return nil }

func startServer(t *testing.T) (httpURL, pushAddr string) {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "users.json"), []byte(`[{"username":"ariel","role":"user","active":true},{"username":"jorge","role":"user","active":true}]`), 0o600)
	os.WriteFile(filepath.Join(dir, "rooms.json"), []byte(`[{"name":"general","members":["ariel","jorge"]}]`), 0o600)
	store, err := storage.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := services.NewChatService(store, nil, nil)
	quiet := log.New(io.Discard, "", 0)
	push := handlers.NewHandler(svc, stubAuth{}, quiet)
	srv := httptest.NewServer(httpapi.New(svc, stubAuth{}, push.Hub(), quiet).Handler())
	t.Cleanup(srv.Close)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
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
	return srv.URL, ln.Addr().String()
}

func TestAPIFlow(t *testing.T) {
	url, _ := startServer(t)
	api, err := client.NewAPI(url, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.Rooms(); !errors.Is(err, models.ErrNotLoggedIn) {
		t.Fatalf("sin sesión el cliente ni debe llamar al servidor: %v", err)
	}
	_, err = api.Login("ariel", "mala")
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 401 {
		t.Fatalf("login inválido debía dar APIError 401: %v", err)
	}
	if _, err := api.Login("ariel", "clave-ariel"); err != nil || !api.LoggedIn() || api.User() != "ariel" {
		t.Fatalf("login válido: %v", err)
	}
	m, err := api.SendRoom("general", "hola")
	if err != nil || m.ID != 1 {
		t.Fatalf("SendRoom: %+v %v", m, err)
	}
	if _, err := api.Edit(1, "hola editado"); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	msgs, err := api.RoomHistory("general", 10)
	if err != nil || len(msgs) != 1 || !msgs[0].Edited {
		t.Fatalf("RoomHistory: %+v %v", msgs, err)
	}
	if err := api.Delete(1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := api.Delete(1); !errors.As(err, &apiErr) || apiErr.Status != 404 {
		t.Fatalf("borrar de nuevo debía dar 404: %v", err)
	}
	if err := api.Logout(); err != nil || api.LoggedIn() {
		t.Fatalf("Logout: %v", err)
	}
}

func TestServerUnreachable(t *testing.T) {
	api, _ := client.NewAPI("http://127.0.0.1:1", 500*time.Millisecond)
	if _, err := api.Login("ariel", "x"); !errors.Is(err, client.ErrUnreachable) {
		t.Fatalf("con el servidor apagado se esperaba ErrUnreachable: %v", err)
	}
	if _, err := client.NewAPI("127.0.0.1:8080", time.Second); err == nil {
		t.Fatal("NewAPI aceptó una dirección sin esquema")
	}
	if _, err := client.Subscribe("127.0.0.1:1", "tok", 500*time.Millisecond); err == nil {
		t.Fatal("Subscribe debía fallar con el canal TCP apagado")
	}
}

// syncBuffer evita carreras entre la consola y la prueba que lee la salida.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestRunConsoleWithRealTimeMessage(t *testing.T) {
	url, push := startServer(t)

	// jorge queda conectado con la consola; ariel le escribe desde otro cliente.
	pr, pw := io.Pipe()
	out := &syncBuffer{}
	api, _ := client.NewAPI(url, 2*time.Second)
	done := make(chan error, 1)
	go func() { done <- client.Run(api, push, pr, out, "jorge", "clave-jorge") }()

	waitFor := func(substr string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if strings.Contains(out.String(), substr) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no apareció %q en la salida:\n%s", substr, out.String())
	}
	waitFor("sesión iniciada como jorge")

	other, _ := client.NewAPI(url, 2*time.Second)
	if _, err := other.Login("ariel", "clave-ariel"); err != nil {
		t.Fatal(err)
	}
	other.SendRoom("general", "mensaje de ariel")
	waitFor("mensaje de ariel")

	io.WriteString(pw, "/room general\n")
	io.WriteString(pw, "respondo desde la consola\n")
	io.WriteString(pw, "/edit 99 algo\n")
	io.WriteString(pw, "/rooms\n")
	waitFor("mensaje 2 enviado a general")
	waitFor("el mensaje no existe")
	waitFor("general (miembro)")
	io.WriteString(pw, "/quit\n")
	if err := <-done; err != nil {
		t.Fatalf("Run terminó con error: %v", err)
	}
	pw.Close()
}

func TestRunWrongPassword(t *testing.T) {
	url, push := startServer(t)
	api, _ := client.NewAPI(url, 2*time.Second)
	out := &syncBuffer{}
	err := client.Run(api, push, strings.NewReader("/rooms\n"), out, "ariel", "incorrecta")
	if err != nil {
		t.Fatal(err)
	}
	s := out.String()
	if !strings.Contains(s, "usuario o contraseña incorrectos") || !strings.Contains(s, "primero inicia sesión") {
		t.Fatalf("salida inesperada:\n%s", s)
	}
}
