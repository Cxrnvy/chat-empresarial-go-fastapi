// Comando client: cliente de consola del chat empresarial.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/client"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	server := flag.String("server", "http://127.0.0.1:8080", "dirección HTTP del servidor (IP y puerto)")
	push := flag.String("push", "127.0.0.1:9090", "IP y puerto del canal TCP de mensajes en tiempo real")
	user := flag.String("user", "", "usuario con el que iniciar sesión al arrancar (opcional)")
	flag.Parse()
	// La contraseña nunca se pasa por parámetro (quedaría en el historial de la terminal): se lee
	// de la variable de entorno CHAT_PASSWORD o se pide por pantalla.
	password := os.Getenv("CHAT_PASSWORD")

	api, err := client.NewAPI(*server, 8*time.Second)
	if err != nil {
		return err
	}
	fmt.Printf("Servidor: %s | tiempo real: %s. Escribe /help para ver los comandos.\n", *server, *push)
	return client.Run(api, *push, os.Stdin, os.Stdout, *user, password)
}
