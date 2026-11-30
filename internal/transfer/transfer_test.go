package transfer

import (
	"errors"
	"testing"
)

func TestValidate(t *testing.T) {
	testCases := []struct {
		name          string
		request       Request
		expectedError error
	}{
		{"valida", Request{"1234567890", "0987654321", 10_000}, nil},
		{"cuenta origen corta", Request{"123", "0987654321", 10_000}, ErrInvalidAccount},
		{"cuenta destino con letras", Request{"1234567890", "09876ABCDE", 10_000}, ErrInvalidAccount},
		{"misma cuenta", Request{"1234567890", "1234567890", 10_000}, ErrSameAccount},
		{"monto cero", Request{"1234567890", "0987654321", 0}, ErrInvalidAmount},
		{"monto negativo", Request{"1234567890", "0987654321", -500}, ErrInvalidAmount},
		{"monto excedido", Request{"1234567890", "0987654321", MaxAmountInCents + 1}, ErrAmountTooHigh},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.request.Validate()
			if !errors.Is(err, testCase.expectedError) {
				t.Fatalf("esperaba %v, obtuve %v", testCase.expectedError, err)
			}
		})
	}
}

func TestCreateAndFind(t *testing.T) {
	service := NewService()

	created, err := service.Create(Request{"1234567890", "0987654321", 25_000})
	if err != nil {
		t.Fatalf("no esperaba error: %v", err)
	}
	if len(created.ID) != 32 {
		t.Fatalf("el ID debe tener 32 caracteres hex, tiene %d", len(created.ID))
	}

	found, err := service.FindByID(created.ID)
	if err != nil {
		t.Fatalf("no esperaba error al buscar: %v", err)
	}
	if found.AmountInCents != 25_000 {
		t.Fatalf("monto incorrecto: %d", found.AmountInCents)
	}
}

func TestFindMissing(t *testing.T) {
	_, err := NewService().FindByID("no-existe")
	if !errors.Is(err, ErrTransferMissing) {
		t.Fatalf("esperaba ErrTransferMissing, obtuve %v", err)
	}
}

func TestMaskAccount(t *testing.T) {
	if masked := MaskAccount("1234567890"); masked != "******7890" {
		t.Fatalf("enmascarado incorrecto: %s", masked)
	}
	if masked := MaskAccount("12"); masked != "****" {
		t.Fatalf("enmascarado incorrecto para cuenta corta: %s", masked)
	}
}
