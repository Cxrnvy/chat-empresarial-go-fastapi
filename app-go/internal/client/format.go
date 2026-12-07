package client

import (
	"fmt"
	"strings"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/protocol"
)

// FormatMessage da formato legible a un mensaje, con su id para poder editarlo o borrarlo.
func FormatMessage(m models.Message) string {
	hora := m.SentAt.Local().Format("15:04:05")
	marca := ""
	if m.Edited {
		marca = " (editado)"
	}
	if m.IsDirect() {
		return fmt.Sprintf("[%s] #%d (privado) %s -> %s: %s%s", hora, m.ID, m.From, m.To, m.Text, marca)
	}
	return fmt.Sprintf("[%s] #%d [%s] %s: %s%s", hora, m.ID, m.Room, m.From, m.Text, marca)
}

// FormatEvent convierte un evento de tiempo real en texto para el usuario.
func FormatEvent(ev protocol.Response) string {
	if ev.Message == nil {
		if ev.Error != "" {
			return "ERROR: " + ev.Error
		}
		return ev.Info
	}
	switch ev.Type {
	case protocol.TypeUpdated:
		return "[editado] " + FormatMessage(*ev.Message)
	case protocol.TypeDeleted:
		return fmt.Sprintf("[borrado] el mensaje #%d fue eliminado", ev.Message.ID)
	default:
		return FormatMessage(*ev.Message)
	}
}

// FormatRooms muestra la lista de salas.
func FormatRooms(rooms []models.RoomInfo) string {
	parts := make([]string, 0, len(rooms))
	for _, r := range rooms {
		if r.Member {
			parts = append(parts, r.Name+" (miembro)")
		} else {
			parts = append(parts, r.Name)
		}
	}
	return "Salas: " + strings.Join(parts, ", ")
}

// FormatHistory muestra un historial.
func FormatHistory(msgs []models.Message) string {
	if len(msgs) == 0 {
		return "Aún no hay mensajes"
	}
	lines := []string{fmt.Sprintf("Historial (%d mensajes):", len(msgs))}
	for _, m := range msgs {
		lines = append(lines, "  "+FormatMessage(m))
	}
	return strings.Join(lines, "\n")
}
