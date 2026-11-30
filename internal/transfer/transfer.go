// Package transfer contiene la lógica de negocio de transferencias.
// No conoce HTTP: así se puede probar sin levantar un servidor (arquitectura hexagonal ligera).
package transfer

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
	"sync"
	"time"
)

// MaxAmountInCents limita el monto por operación (regla de negocio y control antifraude básico).
const MaxAmountInCents int64 = 5_000_000 // 50,000.00 MXN

var (
	ErrInvalidAccount  = errors.New("la cuenta debe tener exactamente 10 dígitos")
	ErrSameAccount     = errors.New("la cuenta origen y destino no pueden ser la misma")
	ErrInvalidAmount   = errors.New("el monto debe ser mayor a cero")
	ErrAmountTooHigh   = errors.New("el monto excede el límite por operación")
	ErrTransferMissing = errors.New("transferencia no encontrada")
)

var accountNumberPattern = regexp.MustCompile(`^[0-9]{10}$`)

// Request es lo que el cliente envía para crear una transferencia.
type Request struct {
	SourceAccount      string `json:"sourceAccount"`
	DestinationAccount string `json:"destinationAccount"`
	AmountInCents      int64  `json:"amountInCents"`
}

// Transfer es una transferencia registrada.
type Transfer struct {
	ID                 string    `json:"id"`
	SourceAccount      string    `json:"sourceAccount"`
	DestinationAccount string    `json:"destinationAccount"`
	AmountInCents      int64     `json:"amountInCents"`
	Status             string    `json:"status"`
	CreatedAt          time.Time `json:"createdAt"`
}

// Validate regresa el primer error que encuentra (early return).
func (request Request) Validate() error {
	if !accountNumberPattern.MatchString(request.SourceAccount) {
		return ErrInvalidAccount
	}
	if !accountNumberPattern.MatchString(request.DestinationAccount) {
		return ErrInvalidAccount
	}
	if request.SourceAccount == request.DestinationAccount {
		return ErrSameAccount
	}
	if request.AmountInCents <= 0 {
		return ErrInvalidAmount
	}
	if request.AmountInCents > MaxAmountInCents {
		return ErrAmountTooHigh
	}
	return nil
}

// Service guarda las transferencias en memoria. En un sistema real sería un repositorio en PostgreSQL.
type Service struct {
	mutex     sync.RWMutex
	transfers map[string]Transfer
	now       func() time.Time
}

func NewService() *Service {
	return &Service{transfers: make(map[string]Transfer), now: time.Now}
}

func (service *Service) Create(request Request) (Transfer, error) {
	if err := request.Validate(); err != nil {
		return Transfer{}, err
	}

	transferID, err := newTransferID()
	if err != nil {
		return Transfer{}, err
	}

	created := Transfer{
		ID:                 transferID,
		SourceAccount:      request.SourceAccount,
		DestinationAccount: request.DestinationAccount,
		AmountInCents:      request.AmountInCents,
		Status:             "COMPLETED",
		CreatedAt:          service.now().UTC(),
	}

	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.transfers[created.ID] = created
	return created, nil
}

func (service *Service) FindByID(transferID string) (Transfer, error) {
	service.mutex.RLock()
	defer service.mutex.RUnlock()

	found, exists := service.transfers[transferID]
	if !exists {
		return Transfer{}, ErrTransferMissing
	}
	return found, nil
}

// newTransferID usa crypto/rand: IDs no predecibles evitan que alguien adivine transferencias ajenas.
func newTransferID() (string, error) {
	randomBytes := make([]byte, 16)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(randomBytes), nil
}

// MaskAccount deja visibles solo los últimos 4 dígitos, para logs y respuestas.
func MaskAccount(accountNumber string) string {
	if len(accountNumber) <= 4 {
		return "****"
	}
	return "******" + accountNumber[len(accountNumber)-4:]
}
