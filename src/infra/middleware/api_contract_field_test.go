package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInvalidJSONNamesTheField(t *testing.T) {
	type spec struct {
		Replicas int `json:"replicas"`
	}
	for body, pointer := range map[string]string{
		`{"spec":{"replicas":"two"}}`: "#/spec/replicas",
		`{"spec":{"extra":1}}`:        "#/spec/extra",
		`{"spec":`:                    "",
	} {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		var dst struct {
			Spec spec `json:"spec"`
		}
		status, code, err := DecodeStrictJSON(r, &dst)
		require.Error(t, err)
		w := httptest.NewRecorder()
		WriteProblem(w, r, status, code, err.Error())
		if pointer == "" {
			require.NotContains(t, w.Body.String(), "pointer", body)
			continue
		}
		require.Contains(t, w.Body.String(), `"pointer":"`+pointer+`"`, body)
	}
}
