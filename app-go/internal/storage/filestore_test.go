package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/models"
)

func seedDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	users := `[{"username":"ariel","role":"user","active":true},{"username":"cesar","role":"admin","active":true}]`
	rooms := `[{"name":"general","members":["ariel","cesar"]}]`
	if err := os.WriteFile(filepath.Join(dir, "users.json"), []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rooms.json"), []byte(rooms), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadUsersAndRooms(t *testing.T) {
	fs, err := NewFileStore(seedDir(t))
	if err != nil {
		t.Fatal(err)
	}
	users, err := fs.LoadUsers()
	if err != nil || len(users) != 2 || !users[1].IsAdmin() {
		t.Fatalf("usuarios cargados incorrectamente: %v, %v", users, err)
	}
	rooms, err := fs.LoadRooms()
	if err != nil || len(rooms) != 1 || !rooms[0].IsMember("cesar") {
		t.Fatalf("salas cargadas incorrectamente: %v, %v", rooms, err)
	}
}

func TestInvalidDataIsRejected(t *testing.T) {
	dir := seedDir(t)
	bad := `[{"username":"Mal Nombre","role":"user","active":true}]`
	if err := os.WriteFile(filepath.Join(dir, "users.json"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	fs, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.LoadUsers(); !errors.Is(err, models.ErrInvalidUsername) {
		t.Fatalf("se esperaba ErrInvalidUsername y se obtuvo %v", err)
	}
}

func TestMissingDirectory(t *testing.T) {
	if _, err := NewFileStore(filepath.Join(t.TempDir(), "no-existe")); err == nil {
		t.Fatal("se aceptó un directorio inexistente")
	}
}

func TestAppendAndReadMessages(t *testing.T) {
	dir := seedDir(t)
	fs, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := fs.NextMessageID(); got != 1 {
		t.Fatalf("el primer id debía ser 1 y fue %d", got)
	}
	at := time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC)
	for i := 1; i <= 3; i++ {
		m, _ := models.NewRoomMessage(fs.NextMessageID(), "ariel", "general", "hola", at)
		if err := fs.AppendMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	msgs, err := fs.Messages()
	if err != nil || len(msgs) != 3 || msgs[2].ID != 3 {
		t.Fatalf("mensajes leídos incorrectamente: %v, %v", msgs, err)
	}
	// Al reabrir el almacenamiento, los ids siguen donde quedaron.
	reopened, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.NextMessageID(); got != 4 {
		t.Fatalf("tras reabrir, el siguiente id debía ser 4 y fue %d", got)
	}
}

func TestCorruptMessagesFile(t *testing.T) {
	dir := seedDir(t)
	if err := os.WriteFile(filepath.Join(dir, "messages.jsonl"), []byte("esto no es json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(dir); err == nil {
		t.Fatal("se aceptó un archivo de mensajes corrupto")
	}
}

func TestUpdateAndDeleteMessage(t *testing.T) {
	dir := seedDir(t)
	fs, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC)
	for i, text := range []string{"uno", "dos", "tres"} {
		m, _ := models.NewRoomMessage(i+1, "ariel", "general", text, at)
		if err := fs.AppendMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	edited, _ := models.NewRoomMessage(2, "ariel", "general", "dos editado", at)
	edited.Edited = true
	if err := fs.UpdateMessage(edited); err != nil {
		t.Fatalf("UpdateMessage: %v", err)
	}
	if _, err := fs.DeleteMessage(1); err != nil {
		t.Fatalf("DeleteMessage: %v", err)
	}
	msgs, err := fs.Messages()
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 || msgs[0].Text != "dos editado" || !msgs[0].Edited || msgs[1].ID != 3 {
		t.Fatalf("contenido inesperado después de editar y borrar: %+v", msgs)
	}
	if err := fs.UpdateMessage(models.Message{ID: 99}); !errors.Is(err, models.ErrMessageNotFound) {
		t.Fatalf("UpdateMessage de un id inexistente: %v", err)
	}
	if _, err := fs.DeleteMessage(99); !errors.Is(err, models.ErrMessageNotFound) {
		t.Fatalf("DeleteMessage de un id inexistente: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "messages.jsonl"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("el historial reescrito debe conservar permisos 0600: %v %v", info, err)
	}
	// El siguiente id no debe repetir uno ya usado, aunque se haya borrado el último mensaje.
	if _, err := fs.DeleteMessage(3); err != nil {
		t.Fatal(err)
	}
	if fs.NextMessageID() != 4 {
		t.Fatalf("NextMessageID = %d, se esperaba 4", fs.NextMessageID())
	}
}
