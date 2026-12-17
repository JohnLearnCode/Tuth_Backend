package validate

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"

	"github.com/tuth/backend/internal/apperror"
)

var v = newValidator()

func newValidator() *validator.Validate {
	val := validator.New(validator.WithRequiredStructEnabled())
	val.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return fld.Name
		}
		return name
	})
	return val
}

// Struct validates a struct and returns an *apperror.Error with field-level
// details on failure.
func Struct(s any) error {
	if err := v.Struct(s); err != nil {
		var ve validator.ValidationErrors
		if errors.As(err, &ve) {
			details := make(map[string]string, len(ve))
			for _, fe := range ve {
				details[fe.Field()] = message(fe)
			}
			return apperror.Validation(details)
		}
		return apperror.BadRequest("invalid request payload").Wrap(err)
	}
	return nil
}

// Var validates a single value against a validation tag.
func Var(field any, tag string) error {
	if err := v.Var(field, tag); err != nil {
		var ve validator.ValidationErrors
		if errors.As(err, &ve) && len(ve) > 0 {
			return apperror.Validation(map[string]string{"value": message(ve[0])})
		}
		return apperror.BadRequest("invalid value").Wrap(err)
	}
	return nil
}

func message(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "this field is required"
	case "email":
		return "must be a valid email address"
	case "min":
		if isSizedKind(fe.Kind()) {
			return fmt.Sprintf("must be at least %s characters long", fe.Param())
		}
		return fmt.Sprintf("must be at least %s", fe.Param())
	case "max":
		if isSizedKind(fe.Kind()) {
			return fmt.Sprintf("must be at most %s characters long", fe.Param())
		}
		return fmt.Sprintf("must be at most %s", fe.Param())
	case "len":
		return fmt.Sprintf("must be exactly %s characters long", fe.Param())
	case "alphanum":
		return "must contain only letters and numbers"
	case "oneof":
		choices := strings.ReplaceAll(fe.Param(), " ", ", ")
		return fmt.Sprintf("must be one of: %s", choices)
	case "url", "uri":
		return "must be a valid URL"
	default:
		return fmt.Sprintf("failed the %q validation", fe.Tag())
	}
}

func isSizedKind(kind reflect.Kind) bool {
	switch kind {
	case reflect.String, reflect.Slice, reflect.Map, reflect.Array:
		return true
	default:
		return false
	}
}
