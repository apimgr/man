package graphql

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casapps/casman/src/common/i18n"
)

func TestGraphQLErrorMessagesUseResolvedLanguage(t *testing.T) {
	h := New("1.0.0", nil)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/server/graphql", nil)
	request = request.WithContext(i18n.WithRequestLanguage(request.Context(), "es"))
	response := httptest.NewRecorder()
	h.ServeGraphQL(response, request)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "Falta el parámetro de consulta obligatorio: query") {
		t.Fatalf("localized GraphQL error = (%d, %q)", response.Code, response.Body.String())
	}
}
