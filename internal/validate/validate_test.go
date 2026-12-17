package validate

import (
	"testing"

	"github.com/tuth/backend/internal/apperror"
)

type sample struct {
	Email string `json:"email" validate:"required,email"`
	Age   int    `json:"age" validate:"required,min=18"`
}

func TestStructValid(t *testing.T) {
	if err := Struct(&sample{Email: "alice@example.com", Age: 25}); err != nil {
		t.Fatalf("Struct() error = %v", err)
	}
}

func TestStructReturnsFieldErrors(t *testing.T) {
	err := Struct(&sample{Email: "not-an-email"})
	appErr, ok := apperror.As(err)
	if !ok {
		t.Fatalf("expected *apperror.Error, got %T", err)
	}
	if appErr.Code != apperror.CodeValidation {
		t.Fatalf("code = %q, want %q", appErr.Code, apperror.CodeValidation)
	}

	details, ok := appErr.Details.(map[string]string)
	if !ok {
		t.Fatalf("details type = %T, want map[string]string", appErr.Details)
	}
	if details["email"] == "" {
		t.Fatal("expected error for email field")
	}
	if details["age"] == "" {
		t.Fatal("expected error for age field")
	}
}

func TestVar(t *testing.T) {
	if err := Var("abc", "alphanum,min=2"); err != nil {
		t.Fatalf("Var() error = %v", err)
	}
	if err := Var("a!", "alphanum"); err == nil {
		t.Fatal("expected error for invalid value")
	}
}
