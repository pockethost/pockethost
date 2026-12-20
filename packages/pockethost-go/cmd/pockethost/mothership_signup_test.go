package main

import (
	"errors"
	"net/http"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

func TestSignupErrorStatus(t *testing.T) {
	for code, want := range map[string]int{
		"invalid":  http.StatusBadRequest,
		"required": http.StatusBadRequest,
		"exists":   http.StatusBadRequest,
		"fail":     http.StatusInternalServerError,
	} {
		var apiErr *router.ApiError
		if !errors.As(signupError("instanceName", code, "m"), &apiErr) {
			t.Fatalf("%s: not an ApiError", code)
		}
		if apiErr.Status != want {
			t.Errorf("%s: status %d, want %d", code, apiErr.Status, want)
		}
		if _, ok := apiErr.Data["instanceName"]; !ok {
			t.Errorf("%s: message not on the field", code)
		}
	}
}
