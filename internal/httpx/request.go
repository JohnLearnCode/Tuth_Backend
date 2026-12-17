package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/tuth/backend/internal/apperror"
)

// DecodeJSON decodes a single JSON object from the request body into dst.
// Unknown fields, wrong types and trailing data are rejected.
func DecodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return apperror.BadRequest("request body is required")
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return mapDecodeError(err)
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperror.BadRequest("request body must contain a single JSON object")
	}

	return nil
}

// DecodeJSONOptional behaves like DecodeJSON but treats an empty body as a
// no-op, leaving dst untouched.
func DecodeJSONOptional(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return mapDecodeError(err)
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return apperror.BadRequest("request body must contain a single JSON object")
	}

	return nil
}

func mapDecodeError(err error) error {
	var maxBytesErr *http.MaxBytesError
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError

	switch {
	case errors.As(err, &maxBytesErr):
		return apperror.PayloadTooLarge("request body is too large")
	case errors.As(err, &syntaxErr):
		return apperror.BadRequest(fmt.Sprintf("malformed JSON at position %d", syntaxErr.Offset))
	case errors.As(err, &typeErr):
		if typeErr.Field == "" {
			return apperror.BadRequest("invalid JSON value type")
		}
		return apperror.BadRequest(fmt.Sprintf("invalid value for field %q", typeErr.Field))
	case errors.Is(err, io.EOF):
		return apperror.BadRequest("request body must not be empty")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.TrimPrefix(err.Error(), "json: unknown field ")
		return apperror.BadRequest(fmt.Sprintf("unknown field %s", field))
	default:
		return apperror.BadRequest("invalid request body")
	}
}
