package handler

import (
	"testing"

	"github.com/tuth/backend/internal/apperror"
)

func TestValidateSlug(t *testing.T) {
	if err := validateSlug("tuth-labs"); err != nil {
		t.Fatalf("validateSlug(valid) error = %v", err)
	}
	if err := validateSlug("abc123"); err != nil {
		t.Fatalf("validateSlug(alphanumeric) error = %v", err)
	}

	for _, slug := range []string{"a", "Upper-Case", "bad slug", "-leading", "trailing-", "có-dấu"} {
		err := validateSlug(slug)
		if err == nil {
			t.Fatalf("validateSlug(%q) expected error", slug)
		}
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeValidation {
			t.Fatalf("validateSlug(%q) error = %v, want validation error", slug, err)
		}
	}
}

func TestValidateSessionMetrics(t *testing.T) {
	neg := -1.0
	if err := validateSessionMetrics(&endSessionRequest{AvgFPS: &neg}); err == nil {
		t.Fatal("expected error for negative avg_fps")
	}

	tooHigh := 101.0
	if err := validateSessionMetrics(&endSessionRequest{PacketLossPct: &tooHigh}); err == nil {
		t.Fatal("expected error for packet_loss_pct > 100")
	}

	ok := 0.5
	bytesSent := int64(100)
	if err := validateSessionMetrics(&endSessionRequest{
		PacketLossPct: &ok,
		AvgFPS:        &ok,
		BytesSent:     &bytesSent,
	}); err != nil {
		t.Fatalf("validateSessionMetrics(valid) error = %v", err)
	}
}
