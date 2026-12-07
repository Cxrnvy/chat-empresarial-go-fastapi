package client

import "testing"

func TestParseCommand(t *testing.T) {
	cases := []struct {
		name    string
		line    string
		room    string
		action  Action
		wantErr bool
	}{
		{"línea vacía", "   ", "", ActionNone, false},
		{"login", "/login ariel", "", ActionLogin, false},
		{"login sin usuario", "/login", "", 0, true},
		{"login con espacios", "/login ariel jorge", "", 0, true},
		{"texto sin sala", "hola", "", 0, true},
		{"texto con sala", "hola", "general", ActionSay, false},
		{"say", "/say general hola a todos", "", ActionSay, false},
		{"say sin texto lo valida el servidor", "/say general", "", ActionSay, false},
		{"dm", "/dm jorge hola", "", ActionDM, false},
		{"dm sin destinatario", "/dm", "", 0, true},
		{"edit", "/edit 3 texto nuevo", "", ActionEdit, false},
		{"edit con id inválido", "/edit tres texto", "", 0, true},
		{"edit con id negativo", "/edit -1 texto", "", 0, true},
		{"delete", "/delete 7", "", ActionDelete, false},
		{"delete sin id", "/delete", "", 0, true},
		{"history con sala y límite", "/history general 5", "", ActionHistory, false},
		{"history usa la sala actual", "/history 5", "general", ActionHistory, false},
		{"history sin sala", "/history", "", 0, true},
		{"dmhistory", "/dmhistory jorge 3", "", ActionDMHistory, false},
		{"dmhistory con límite inválido", "/dmhistory jorge tres", "", 0, true},
		{"room es local", "/room general", "", ActionSetRoom, false},
		{"ayuda", "/help", "", ActionHelp, false},
		{"salir", "/quit", "", ActionQuit, false},
		{"comando desconocido", "/volar", "", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseCommand(tc.line, tc.room)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, se esperaba error: %v", err, tc.wantErr)
			}
			if !tc.wantErr && got.Action != tc.action {
				t.Fatalf("acción = %v, se esperaba %v", got.Action, tc.action)
			}
		})
	}
}

func TestParseCommandFields(t *testing.T) {
	c, _ := ParseCommand("/edit 12 hola de nuevo", "")
	if c.ID != 12 || c.Text != "hola de nuevo" {
		t.Fatalf("campos de /edit: %+v", c)
	}
	c, _ = ParseCommand("/history proyectos 7", "general")
	if c.Room != "proyectos" || c.Limit != 7 {
		t.Fatalf("campos de /history: %+v", c)
	}
	c, _ = ParseCommand("/say general", "")
	if c.Text != "" || c.Room != "general" {
		t.Fatalf("el cliente debe enviar el mensaje vacío al servidor para que lo valide: %+v", c)
	}
}
