package httpapi

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"time"
)

const maxRequestBodyBytes = 1 << 20 // 1 MB: evita que un cuerpo gigante tumbe el servicio

// securityHeaders agrega cabeceras que el escaneo DAST (OWASP ZAP) revisa.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		headers := writer.Header()
		headers.Set("X-Content-Type-Options", "nosniff")
		headers.Set("X-Frame-Options", "DENY")
		headers.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		headers.Set("Referrer-Policy", "no-referrer")
		headers.Set("Cache-Control", "no-store")
		headers.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		request.Body = http.MaxBytesReader(writer, request.Body, maxRequestBodyBytes)
		next.ServeHTTP(writer, request)
	})
}

// requireAPIKey compara en tiempo constante para no filtrar información por timing.
// En producción usarías OAuth2/JWT; la API key mantiene el laboratorio simple.
func requireAPIKey(expectedAPIKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		providedAPIKey := request.Header.Get("X-API-Key")
		if expectedAPIKey == "" || subtle.ConstantTimeCompare([]byte(providedAPIKey), []byte(expectedAPIKey)) != 1 {
			writeError(writer, http.StatusUnauthorized, "no autorizado")
			return
		}
		next.ServeHTTP(writer, request)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (recorder *statusRecorder) WriteHeader(statusCode int) {
	recorder.statusCode = statusCode
	recorder.ResponseWriter.WriteHeader(statusCode)
}

// accessLog escribe logs estructurados en JSON (los lee CloudWatch). Nunca loguea cuerpos ni secretos.
func accessLog(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		recorder := &statusRecorder{ResponseWriter: writer, statusCode: http.StatusOK}
		next.ServeHTTP(recorder, request)
		logger.Info("request",
			"method", request.Method,
			"path", request.URL.Path,
			"status", recorder.statusCode,
			"durationMs", time.Since(startedAt).Milliseconds(),
		)
	})
}
