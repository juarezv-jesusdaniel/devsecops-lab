package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/juarezv-jesusdaniel/devsecops-lab/internal/transfer"
)

const testAPIKey = "clave-de-prueba"

func newTestServer() *httptest.Server {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return httptest.NewServer(NewRouter(transfer.NewService(), testAPIKey, logger))
}

func sendRequest(t *testing.T, method, url, apiKey, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if apiKey != "" {
		request.Header.Set("X-API-Key", apiKey)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func TestHealthIsPublicAndHasSecurityHeaders(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	response := sendRequest(t, http.MethodGet, server.URL+"/health", "", "")
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("esperaba 200, obtuve %d", response.StatusCode)
	}
	if response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("falta la cabecera X-Content-Type-Options")
	}
}

func TestTransfersRequireAPIKey(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	withoutKey := sendRequest(t, http.MethodPost, server.URL+"/api/v1/transfers", "", `{}`)
	defer withoutKey.Body.Close()
	if withoutKey.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sin API key esperaba 401, obtuve %d", withoutKey.StatusCode)
	}

	wrongKey := sendRequest(t, http.MethodPost, server.URL+"/api/v1/transfers", "incorrecta", `{}`)
	defer wrongKey.Body.Close()
	if wrongKey.StatusCode != http.StatusUnauthorized {
		t.Fatalf("con API key incorrecta esperaba 401, obtuve %d", wrongKey.StatusCode)
	}
}

func TestCreateTransfer(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	validBody := `{"sourceAccount":"1234567890","destinationAccount":"0987654321","amountInCents":15000}`
	response := sendRequest(t, http.MethodPost, server.URL+"/api/v1/transfers", testAPIKey, validBody)
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("esperaba 201, obtuve %d", response.StatusCode)
	}
}

func TestCreateTransferRejectsInvalidInput(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	testCases := map[string]struct {
		body           string
		expectedStatus int
	}{
		"json roto":         {`{"sourceAccount":`, http.StatusBadRequest},
		"campo desconocido": {`{"sourceAccount":"1234567890","isAdmin":true}`, http.StatusBadRequest},
		"monto excedido":    {`{"sourceAccount":"1234567890","destinationAccount":"0987654321","amountInCents":999999999}`, http.StatusUnprocessableEntity},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			response := sendRequest(t, http.MethodPost, server.URL+"/api/v1/transfers", testAPIKey, testCase.body)
			defer response.Body.Close()
			if response.StatusCode != testCase.expectedStatus {
				t.Fatalf("esperaba %d, obtuve %d", testCase.expectedStatus, response.StatusCode)
			}
		})
	}
}

func TestGetMissingTransfer(t *testing.T) {
	server := newTestServer()
	defer server.Close()

	response := sendRequest(t, http.MethodGet, server.URL+"/api/v1/transfers/no-existe", testAPIKey, "")
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("esperaba 404, obtuve %d", response.StatusCode)
	}
}
