package authclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fakeFastAPI imita las rutas de /auth del servicio real con respuestas fijas.
func fakeFastAPI() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("boom") != "" {
			w.WriteHeader(500)
			return
		}
		var in struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Username == "ariel" && in.Password == "clave-de-prueba-1" {
			w.Write([]byte(`{"access_token":"tok123","token_type":"bearer","expires_in":28800,"role":"user"}`))
			return
		}
		w.WriteHeader(401)
		w.Write([]byte(`{"detail":"Invalid username or password."}`))
	})
	mux.HandleFunc("GET /auth/validate", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok123" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"username":"ariel","role":"user"}`))
	})
	mux.HandleFunc("POST /auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok123" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"detail":"Session closed."}`))
	})
	return httptest.NewServer(mux)
}

func TestLoginValidateLogout(t *testing.T) {
	srv := fakeFastAPI()
	defer srv.Close()
	c, err := New(srv.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	tok, err := c.Login(ctx, "ariel", "clave-de-prueba-1")
	if err != nil || tok.Value != "tok123" || tok.ExpiresIn != 28800 || tok.Role != "user" {
		t.Fatalf("login válido: %+v %v", tok, err)
	}
	if _, err := c.Login(ctx, "ariel", "otra"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("credenciales incorrectas: %v", err)
	}
	id, err := c.Validate(ctx, "tok123")
	if err != nil || id.Username != "ariel" || id.IsAdmin() {
		t.Fatalf("validate válido: %+v %v", id, err)
	}
	if _, err := c.Validate(ctx, "falso"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token falso: %v", err)
	}
	if err := c.Logout(ctx, "tok123"); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if err := c.Logout(ctx, "falso"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("logout con token falso: %v", err)
	}
}

func TestServiceUnavailable(t *testing.T) {
	srv := fakeFastAPI()
	url := srv.URL
	srv.Close() // el servicio "se cae"
	c, _ := New(url, 500*time.Millisecond)
	ctx := context.Background()
	if _, err := c.Login(ctx, "ariel", "x"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("login con FastAPI caído: %v", err)
	}
	if _, err := c.Validate(ctx, "tok123"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("validate con FastAPI caído: %v", err)
	}
}

func TestServerErrorIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	c, _ := New(srv.URL, time.Second)
	if _, err := c.Login(context.Background(), "a", "b"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("un 500 debe verse como servicio no disponible: %v", err)
	}
}

func TestNewRejectsBadURL(t *testing.T) {
	for _, bad := range []string{"", "127.0.0.1:8000", "ftp://x", "http://"} {
		if _, err := New(bad, time.Second); err == nil {
			t.Fatalf("New aceptó %q", bad)
		}
	}
}
