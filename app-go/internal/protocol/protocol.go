// Package protocol define lo que se intercambian el cliente y el servidor.
//
// Hay dos canales. Las operaciones del sistema (iniciar sesión, enviar, consultar, editar, borrar)
// viajan por HTTP con cuerpos JSON, que son los tipos de la segunda mitad de este archivo. Los
// mensajes en tiempo real llegan por una conexión TCP aparte: cada evento es un objeto JSON en una
// sola línea (JSON Lines), que es el tipo Response.
package protocol

import "github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"

// Comandos del canal TCP. Solo existen dos: suscribirse con un token y despedirse.
const (
	CmdSubscribe = "subscribe"
	CmdQuit      = "quit"
)

// Tipos de evento que el servidor empuja por TCP.
const (
	TypeResponse = "response"        // confirmación o error de la suscripción
	TypeMessage  = "message"         // mensaje nuevo
	TypeUpdated  = "message_updated" // un mensaje fue editado
	TypeDeleted  = "message_deleted" // un mensaje fue borrado (solo trae el id y dónde estaba)
)

// Request es lo que el cliente envía por el canal TCP.
type Request struct {
	Cmd   string `json:"cmd"`
	Token string `json:"token,omitempty"`
}

// Response es un evento que el servidor envía por el canal TCP.
type Response struct {
	Type    string          `json:"type"`
	OK      bool            `json:"ok"`
	Cmd     string          `json:"cmd,omitempty"`
	Error   string          `json:"error,omitempty"`
	Info    string          `json:"info,omitempty"`
	Message *models.Message `json:"message,omitempty"`
}

// ---- Cuerpos JSON del canal HTTP ----

// LoginRequest es el cuerpo de POST /login.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// LoginResponse es lo que devuelve POST /login.
type LoginResponse struct {
	Token     string `json:"token"`
	ExpiresIn int    `json:"expires_in"`
	Username  string `json:"username"`
	Role      string `json:"role"`
}

// TextRequest es el cuerpo de los endpoints que envían o editan un mensaje.
type TextRequest struct {
	Text string `json:"text"`
}

// ErrorBody es el cuerpo de cualquier respuesta de error.
type ErrorBody struct {
	Error string `json:"error"`
}

// InfoBody es una confirmación sencilla.
type InfoBody struct {
	Info string `json:"info"`
}

// MessagesBody lleva una lista de mensajes.
type MessagesBody struct {
	Messages []models.Message `json:"messages"`
}

// RoomsBody lleva la lista de salas.
type RoomsBody struct {
	Rooms []models.RoomInfo `json:"rooms"`
}

// UsersBody lleva a las personas conectadas.
type UsersBody struct {
	Users []string `json:"users"`
}
