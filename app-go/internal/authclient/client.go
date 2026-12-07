// Package authclient habla con el servicio de autenticación FastAPI usando net/http.
// El servidor de chat no guarda contraseñas ni genera tokens: le pregunta todo a FastAPI.
package authclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Errores que esta capa le explica al resto del servidor.
var (
	ErrInvalidCredentials = errors.New("usuario o contraseña incorrectos")
	ErrInvalidToken       = errors.New("la sesión no es válida o ya venció, inicia sesión de nuevo")
	ErrUnavailable        = errors.New("el servicio de autenticación no está disponible, intenta más tarde")
)

const maxBody = 1 << 20 // 1 MiB: más que suficiente para las respuestas de FastAPI

// Token es lo que entrega FastAPI al iniciar sesión.
type Token struct {
	Value     string
	ExpiresIn int
	Role      string
}

// Identity es la persona a la que pertenece un token válido.
type Identity struct {
	Username string
	Role     string
}

// IsAdmin indica si el rol informado por FastAPI es administrador.
func (i Identity) IsAdmin() bool { return i.Role == "admin" }

// Client es el cliente HTTP de FastAPI. Reutiliza un único http.Client con tiempo máximo.
type Client struct {
	baseURL string
	http    *http.Client
}

// New crea el cliente. baseURL debe ser algo como http://127.0.0.1:8000 y timeout limita cada llamada.
func New(baseURL string, timeout time.Duration) (*Client, error) {
	u, err := url.Parse(baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("la dirección del servicio de autenticación no es válida: %q", baseURL)
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: timeout}}, nil
}

// Login envía las credenciales a POST /auth/login. FastAPI responde siempre con el mismo error
// cuando algo falla, y aquí se traduce a ErrInvalidCredentials sin dar más pistas.
func (c *Client) Login(ctx context.Context, username, password string) (Token, error) {
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	status, data, err := c.do(ctx, http.MethodPost, "/auth/login", "", body)
	if err != nil {
		return Token{}, err
	}
	switch {
	case status == http.StatusOK:
		var out struct {
			AccessToken string `json:"access_token"`
			ExpiresIn   int    `json:"expires_in"`
			Role        string `json:"role"`
		}
		if err := json.Unmarshal(data, &out); err != nil || out.AccessToken == "" {
			return Token{}, fmt.Errorf("%w: respuesta inesperada de /auth/login", ErrUnavailable)
		}
		return Token{Value: out.AccessToken, ExpiresIn: out.ExpiresIn, Role: out.Role}, nil
	case status == http.StatusUnauthorized || status == http.StatusUnprocessableEntity || status == http.StatusBadRequest:
		return Token{}, ErrInvalidCredentials
	default:
		return Token{}, fmt.Errorf("%w (código %d)", ErrUnavailable, status)
	}
}

// Validate pregunta a GET /auth/validate de quién es el token y qué rol tiene.
func (c *Client) Validate(ctx context.Context, token string) (Identity, error) {
	status, data, err := c.do(ctx, http.MethodGet, "/auth/validate", token, nil)
	if err != nil {
		return Identity{}, err
	}
	switch {
	case status == http.StatusOK:
		var out struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		}
		if err := json.Unmarshal(data, &out); err != nil || out.Username == "" {
			return Identity{}, fmt.Errorf("%w: respuesta inesperada de /auth/validate", ErrUnavailable)
		}
		return Identity{Username: out.Username, Role: out.Role}, nil
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return Identity{}, ErrInvalidToken
	default:
		return Identity{}, fmt.Errorf("%w (código %d)", ErrUnavailable, status)
	}
}

// Logout revoca el token en FastAPI (POST /auth/logout).
func (c *Client) Logout(ctx context.Context, token string) error {
	status, _, err := c.do(ctx, http.MethodPost, "/auth/logout", token, nil)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusUnauthorized:
		return ErrInvalidToken
	default:
		return fmt.Errorf("%w (código %d)", ErrUnavailable, status)
	}
}

// do hace una llamada y devuelve el código HTTP y el cuerpo. Cualquier fallo de red (servicio caído,
// tiempo agotado) se convierte en ErrUnavailable.
func (c *Client) do(ctx context.Context, method, path, token string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, nil, fmt.Errorf("no se pudo armar la solicitud: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return resp.StatusCode, data, nil
}
