package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/juarezv-jesusdaniel/devsecops-lab/internal/transfer"
)

type errorResponse struct {
	Error string `json:"error"`
}

// NewRouter arma las rutas. /health queda público para el health check del ALB;
// todo lo de /api/v1 requiere API key.
func NewRouter(service *transfer.Service, apiKey string, logger *slog.Logger) http.Handler {
	protectedRoutes := http.NewServeMux()
	protectedRoutes.HandleFunc("POST /api/v1/transfers", createTransfer(service, logger))
	protectedRoutes.HandleFunc("GET /api/v1/transfers/{transferID}", getTransfer(service))

	router := http.NewServeMux()
	router.HandleFunc("GET /health", health)
	router.Handle("/api/v1/", requireAPIKey(apiKey, protectedRoutes))

	return accessLog(logger, securityHeaders(router))
}

func health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "UP"})
}

func createTransfer(service *transfer.Service, logger *slog.Logger) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		var transferRequest transfer.Request
		decoder := json.NewDecoder(request.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&transferRequest); err != nil {
			writeError(writer, http.StatusBadRequest, "cuerpo JSON inválido")
			return
		}

		created, err := service.Create(transferRequest)
		if err != nil {
			writeError(writer, statusForError(err), err.Error())
			return
		}

		logger.Info("transferencia creada",
			"transferId", created.ID,
			"sourceAccount", transfer.MaskAccount(created.SourceAccount),
			"destinationAccount", transfer.MaskAccount(created.DestinationAccount),
		)
		writeJSON(writer, http.StatusCreated, created)
	}
}

func getTransfer(service *transfer.Service) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		found, err := service.FindByID(request.PathValue("transferID"))
		if err != nil {
			writeError(writer, statusForError(err), err.Error())
			return
		}
		writeJSON(writer, http.StatusOK, found)
	}
}

// statusForError traduce errores de negocio a HTTP. Lo desconocido es 500 con mensaje genérico,
// para no exponer detalles internos (OWASP: manejo de condiciones excepcionales).
func statusForError(err error) int {
	if errors.Is(err, transfer.ErrTransferMissing) {
		return http.StatusNotFound
	}
	if errors.Is(err, transfer.ErrInvalidAccount) ||
		errors.Is(err, transfer.ErrSameAccount) ||
		errors.Is(err, transfer.ErrInvalidAmount) ||
		errors.Is(err, transfer.ErrAmountTooHigh) {
		return http.StatusUnprocessableEntity
	}
	return http.StatusInternalServerError
}

func writeJSON(writer http.ResponseWriter, statusCode int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(statusCode)
	_ = json.NewEncoder(writer).Encode(body)
}

func writeError(writer http.ResponseWriter, statusCode int, message string) {
	if statusCode == http.StatusInternalServerError {
		message = "error interno"
	}
	writeJSON(writer, statusCode, errorResponse{Error: message})
}
