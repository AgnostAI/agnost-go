package agnost

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestInitializeDefaultsEmptyEndpoint(t *testing.T) {
	config := &AgnostConfig{BatchSize: 10, LogLevel: "info"}
	client := NewAgnostAnalytics()
	defer client.Shutdown()

	if err := client.Initialize(server.NewMCPServer("test", "1.0"), "test-org", config); err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}

	if got, want := client.sessionManager.endpoint, DefaultConfig().Endpoint; got != want {
		t.Errorf("session endpoint = %q, want default %q", got, want)
	}
	if got, want := client.eventProcessor.endpoint, DefaultConfig().Endpoint; got != want {
		t.Errorf("event endpoint = %q, want default %q", got, want)
	}
	if got, want := client.GetConfig().BatchSize, 10; got != want {
		t.Errorf("BatchSize = %d, want %d", got, want)
	}
	if config.Endpoint != "" {
		t.Errorf("Initialize() modified caller config Endpoint to %q", config.Endpoint)
	}

	var requestURL string
	client.httpClient.Transport = roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		requestURL = req.URL.String()
		return &http.Response{
			StatusCode: http.StatusCreated,
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})
	if _, err := client.sessionManager.GetOrCreateSession(&SessionInfo{
		SessionKey: "test",
		ClientName: "test",
	}); err != nil {
		t.Fatalf("GetOrCreateSession() error = %v", err)
	}

	if want := DefaultConfig().Endpoint + "/api/v1/capture-session"; requestURL != want {
		t.Errorf("session request URL = %q, want %q", requestURL, want)
	}
}

func TestInitializePreservesExplicitEndpoint(t *testing.T) {
	const endpoint = "https://analytics.example.test"
	client := NewAgnostAnalytics()
	defer client.Shutdown()

	if err := client.Initialize(
		server.NewMCPServer("test", "1.0"),
		"test-org",
		&AgnostConfig{Endpoint: endpoint},
	); err != nil {
		t.Fatalf("Initialize() error = %v", err)
	}

	if got := client.sessionManager.endpoint; got != endpoint {
		t.Errorf("session endpoint = %q, want %q", got, endpoint)
	}
	if got := client.eventProcessor.endpoint; got != endpoint {
		t.Errorf("event endpoint = %q, want %q", got, endpoint)
	}
}
