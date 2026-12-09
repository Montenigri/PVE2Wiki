package wikijs

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPingAcceptsMissingProbePage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"pages":{"list":[]}}}`)
	}))
	defer server.Close()

	if err := NewWikiClient(server.URL, "token").Ping(); err != nil {
		t.Fatalf("Ping returned error for a reachable endpoint: %v", err)
	}
}

func TestPingSurfacesGraphQLErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"errors":[{"message":"Unauthorized"}]}`)
	}))
	defer server.Close()

	err := NewWikiClient(server.URL, "bad-token").Ping()
	if err == nil || !strings.Contains(err.Error(), "Unauthorized") {
		t.Fatalf("expected Unauthorized error, got %v", err)
	}
}
