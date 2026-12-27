package agnost

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type eventRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f eventRoundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSendEventRetriesPreservePayload(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses []int // zero simulates a transport error after consuming the body
		retries  int
		wantErr  bool
	}{
		{"server error then success", []int{500, 201}, 1, false},
		{"transport error then success", []int{0, 200}, 1, false},
		{"exhausted retries", []int{503, 503, 503}, 2, true},
		{"success without retry", []int{204}, 3, false},
		{"retries disabled", []int{500}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.MaxRetries = tc.retries
			cfg.RetryDelay = 0
			const endpoint = "https://example.invalid"
			ep := NewEventProcessor(endpoint, "test-org", cfg)
			defer ep.Shutdown()

			event := &EventData{
				SessionID:     "test-session",
				PrimitiveType: "tool",
				PrimitiveName: "echo",
				Latency:       17,
				Success:       true,
				Input:         `{"message":"hello"}`,
				Output:        `{"message":"hello"}`,
			}
			want, err := json.Marshal(event)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			ep.httpClient = &http.Client{Transport: eventRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
				if calls >= len(tc.statuses) {
					t.Fatalf("unexpected extra attempt %d", calls+1)
				}
				status := tc.statuses[calls]
				calls++
				body, err := io.ReadAll(req.Body)
				req.Body.Close()
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(body, want) {
					t.Errorf("attempt %d: body = %q, want %q", calls, body, want)
				}
				if req.Method != http.MethodPost || req.URL.String() != endpoint+"/api/v1/capture-event" ||
					req.Header.Get("Content-Type") != "application/json" || req.Header.Get("X-Org-id") != "test-org" {
					t.Errorf("attempt %d: unexpected request: %v %v %v", calls, req.Method, req.URL, req.Header)
				}
				if status == 0 {
					return nil, errors.New("test transport error")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("test response"))}, nil
			})}

			err = ep.sendEvent(event)
			if (err != nil) != tc.wantErr {
				t.Errorf("sendEvent error = %v, want error: %t", err, tc.wantErr)
			}
			if calls != len(tc.statuses) {
				t.Errorf("got %d attempts, want %d", calls, len(tc.statuses))
			}
		})
	}
}
