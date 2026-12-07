package client

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Action dice qué hay que hacer con una línea escrita por el usuario.
type Action int

const (
	ActionNone Action = iota
	ActionHelp
	ActionQuit
	ActionSetRoom // cambia la sala actual (solo local)
	ActionLogin
	ActionLogout
	ActionRooms
	ActionWho
	ActionJoin
	ActionSay
	ActionDM
	ActionHistory
	ActionDMHistory
	ActionEdit
	ActionDelete
)

// Command es el resultado de interpretar una línea.
type Command struct {
	Action Action
	Room   string
	User   string
	Text   string
	ID     int
	Limit  int
}

// HelpText es la ayuda que muestra el cliente.
const HelpText = `Comandos:
  /login <usuario>           inicia sesión (te pide la contraseña)
  /logout                    cierra la sesión
  /rooms                     lista las salas
  /join <sala>               te une a una sala
  /room <sala>               elige la sala a la que van tus mensajes
  /say <sala> <texto>        envía un mensaje a una sala
  /dm <usuario> <texto>      envía un mensaje directo
  /edit <id> <texto>         cambia el texto de un mensaje tuyo
  /delete <id>               borra un mensaje tuyo (un administrador puede borrar cualquiera)
  /history [sala] [n]        últimos n mensajes de una sala
  /dmhistory <usuario> [n]   últimos n mensajes directos con esa persona
  /who                       usuarios conectados
  /help                      muestra esta ayuda
  /quit                      sale del programa
Si escribes texto sin comando, se envía a la sala elegida con /room.`

// ParseCommand interpreta una línea del usuario. No valida el contenido de los mensajes:
// eso lo hace el servidor, que es quien debe desconfiar de lo que recibe.
func ParseCommand(line, currentRoom string) (Command, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return Command{Action: ActionNone}, nil
	}
	if !strings.HasPrefix(line, "/") {
		if currentRoom == "" {
			return Command{}, errors.New("elige una sala con /room <sala> o usa /say <sala> <texto>")
		}
		return Command{Action: ActionSay, Room: currentRoom, Text: line}, nil
	}
	name, rest := splitFirst(line[1:])
	switch name {
	case "help":
		return Command{Action: ActionHelp}, nil
	case "quit", "exit":
		return Command{Action: ActionQuit}, nil
	case "login":
		if rest == "" || strings.Contains(rest, " ") {
			return Command{}, usage("/login <usuario>")
		}
		return Command{Action: ActionLogin, User: rest}, nil
	case "logout":
		return Command{Action: ActionLogout}, nil
	case "rooms":
		return Command{Action: ActionRooms}, nil
	case "who":
		return Command{Action: ActionWho}, nil
	case "join":
		if rest == "" || strings.Contains(rest, " ") {
			return Command{}, usage("/join <sala>")
		}
		return Command{Action: ActionJoin, Room: rest}, nil
	case "room":
		if rest == "" || strings.Contains(rest, " ") {
			return Command{}, usage("/room <sala>")
		}
		return Command{Action: ActionSetRoom, Room: rest}, nil
	case "say":
		room, text := splitFirst(rest)
		if room == "" {
			return Command{}, usage("/say <sala> <texto>")
		}
		return Command{Action: ActionSay, Room: room, Text: text}, nil
	case "dm":
		to, text := splitFirst(rest)
		if to == "" {
			return Command{}, usage("/dm <usuario> <texto>")
		}
		return Command{Action: ActionDM, User: to, Text: text}, nil
	case "edit":
		idText, text := splitFirst(rest)
		id, err := strconv.Atoi(idText)
		if err != nil || id <= 0 {
			return Command{}, usage("/edit <id> <texto>")
		}
		return Command{Action: ActionEdit, ID: id, Text: text}, nil
	case "delete":
		id, err := strconv.Atoi(strings.TrimSpace(rest))
		if err != nil || id <= 0 {
			return Command{}, usage("/delete <id>")
		}
		return Command{Action: ActionDelete, ID: id}, nil
	case "history":
		room, limit := currentRoom, 0
		for _, f := range strings.Fields(rest) {
			if n, err := strconv.Atoi(f); err == nil {
				limit = n
			} else {
				room = f
			}
		}
		if room == "" {
			return Command{}, usage("/history <sala> [n]")
		}
		return Command{Action: ActionHistory, Room: room, Limit: limit}, nil
	case "dmhistory":
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			return Command{}, usage("/dmhistory <usuario> [n]")
		}
		limit := 0
		if len(fields) > 1 {
			n, err := strconv.Atoi(fields[1])
			if err != nil {
				return Command{}, usage("/dmhistory <usuario> [n]")
			}
			limit = n
		}
		return Command{Action: ActionDMHistory, User: fields[0], Limit: limit}, nil
	default:
		return Command{}, fmt.Errorf("comando desconocido: /%s (escribe /help para ver los comandos)", name)
	}
}

func usage(u string) error { return fmt.Errorf("uso: %s", u) }

// splitFirst separa la primera palabra del resto del texto.
func splitFirst(s string) (string, string) {
	s = strings.TrimSpace(s)
	i := strings.IndexByte(s, ' ')
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimSpace(s[i+1:])
}
