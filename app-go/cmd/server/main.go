// Comando server: servidor del chat empresarial.
// Escucha en dos puertos: HTTP (net/http) para las operaciones y TCP (net) para los mensajes en tiempo real.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/authclient"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/handlers"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/httpapi"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/services"
	"github.com/Cxrnvy/chat-empresarial-go-fastapi/app-go/internal/storage"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	httpAddr := flag.String("http", "127.0.0.1:8080", "IP y puerto de la API HTTP")
	pushAddr := flag.String("push", "127.0.0.1:9090", "IP y puerto del canal TCP de mensajes en tiempo real")
	authURL := flag.String("auth-url", "http://127.0.0.1:8000", "dirección del servicio de autenticación FastAPI")
	dataDir := flag.String("data", "data", "directorio con users.json, rooms.json y messages.jsonl")
	flag.Parse()

	logger := log.New(os.Stdout, "", log.LstdFlags)

	store, err := storage.NewFileStore(*dataDir)
	if err != nil {
		return err
	}
	svc, err := services.NewChatService(store, nil, nil)
	if err != nil {
		return err
	}
	auth, err := authclient.New(*authURL, 5*time.Second)
	if err != nil {
		return err
	}
	push := handlers.NewHandler(svc, auth, logger)
	api := httpapi.New(svc, auth, push.Hub(), logger)

	// Canal TCP (paquete net).
	ln, err := net.Listen("tcp", *pushAddr)
	if err != nil {
		return fmt.Errorf("no se pudo escuchar el canal TCP en %s: %w", *pushAddr, err)
	}
	// API HTTP (paquete net/http), con tiempos máximos para que una conexión lenta no se quede colgada.
	srv := &http.Server{
		Addr:              *httpAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	httpLn, err := net.Listen("tcp", *httpAddr)
	if err != nil {
		ln.Close()
		return fmt.Errorf("no se pudo escuchar la API HTTP en %s: %w", *httpAddr, err)
	}
	logger.Printf("API HTTP en %s | canal TCP en %s | autenticación en %s | datos en %s", httpLn.Addr(), ln.Addr(), *authURL, *dataDir)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-stop
		logger.Println("apagando el servidor")
		ln.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					return
				}
				logger.Printf("error al aceptar una conexión TCP: %v", err)
				continue
			}
			go push.ServeConn(conn)
		}
	}()

	if err := srv.Serve(httpLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
