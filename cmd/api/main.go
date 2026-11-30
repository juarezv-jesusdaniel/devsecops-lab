package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/juarezv-jesusdaniel/devsecops-lab/internal/httpapi"
	"github.com/juarezv-jesusdaniel/devsecops-lab/internal/transfer"
)

func main() {
	// La imagen distroless no trae curl, así que el propio binario hace el health check del contenedor.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck())
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// API_KEY llega como variable de entorno. En ECS la inyecta Secrets Manager; nunca va en el código.
	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		logger.Error("falta la variable de entorno API_KEY")
		os.Exit(1)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Timeouts explícitos: sin ellos el servidor es vulnerable a ataques tipo Slowloris (gosec G112).
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           httpapi.NewRouter(transfer.NewService(), apiKey, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("servidor iniciado", "port", port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("el servidor falló", "error", err)
			os.Exit(1)
		}
	}()

	// Apagado ordenado: ECS manda SIGTERM antes de matar el contenedor en cada despliegue.
	stopSignal := make(chan os.Signal, 1)
	signal.Notify(stopSignal, syscall.SIGINT, syscall.SIGTERM)
	<-stopSignal

	shutdownContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		logger.Error("error en el apagado", "error", err)
	}
	logger.Info("servidor detenido")
}

func runHealthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return 1
	}

	client := http.Client{Timeout: 3 * time.Second}
	healthURL := fmt.Sprintf("http://127.0.0.1:%d/health", portNumber)
	// Host fijo (127.0.0.1) y puerto validado como número entre 1 y 65535: no hay SSRF posible.
	response, err := client.Get(healthURL) // #nosec G704 -- URL a localhost con puerto validado
	if err != nil {
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
