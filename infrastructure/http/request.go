package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

const maxBodySize = 64 << 10

var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		return name
	})
	return v
}

// decode reads a JSON body into target and checks its `validate` tags. When it
// returns false, the request has been answered.
func decode(c *gin.Context, target any) bool { return decodeUpTo(c, target, maxBodySize) }

// decodeUpTo is decode for a body of up to limit bytes.
func decodeUpTo(c *gin.Context, target any, limit int64) bool {
	if kind, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || kind != "application/json" {
		abort(c, http.StatusBadRequest, "JSON_REQUIRED")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		abort(c, http.StatusBadRequest, "MALFORMED_BODY")
		return false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		abort(c, http.StatusBadRequest, "MALFORMED_BODY")
		return false
	}
	var invalid validator.ValidationErrors
	if errors.As(validate.Struct(target), &invalid) {
		fields := make([]fieldError, len(invalid))
		for i, f := range invalid {
			fields[i] = fieldError{Field: f.Field(), Code: strings.ToUpper("invalid_" + f.Tag())}
		}
		abort(c, http.StatusBadRequest, "VALIDATION_FAILED", fields...)
		return false
	}
	return true
}
