package enrich

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientCredentialsCachingAndEnrich(t *testing.T) {
	tokenCalls := 0
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			tokenCalls++
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "client_credentials" {
				t.Errorf("grant_type = %q", r.Form.Get("grant_type"))
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok_123", "expires_in": 60})
		case "/v1/enrich/workout-text":
			if r.Header.Get("Authorization") != "Bearer tok_123" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"exercises": []any{map[string]any{"name": "Squat"}}})
		case "/v1/enrich/meal-photo":
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				t.Errorf("content-type = %q", r.Header.Get("Content-Type"))
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
		case "/.well-known/agent-card.json":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "Health by Mighty enrichment agent"})
		case "/a2a":
			if r.Header.Get("A2A-Version") != "1.0" {
				t.Errorf("A2A-Version = %q", r.Header.Get("A2A-Version"))
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": 1,
				"result": map[string]any{"message": map[string]any{"role": "ROLE_AGENT", "parts": []any{map[string]any{"text": "ok"}}}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ts := NewClientCredentialsTokenSource(ClientCredentialsConfig{
		ClientID: "lcc_1", ClientSecret: "lcs_1",
		TokenURL: srv.URL + "/oauth/token", Resource: srv.URL,
		HTTPClient: srv.Client(), Now: func() time.Time { return now },
	})
	client := New(srv.URL, ts)
	client.HTTPClient = srv.Client()

	out, err := client.EnrichWorkoutText(context.Background(), EnrichTextInput{Text: "squat 5x5"})
	if err != nil {
		t.Fatalf("EnrichWorkoutText: %v", err)
	}
	if len(out["exercises"].([]any)) != 1 {
		t.Fatalf("exercises = %v", out["exercises"])
	}
	if _, err := client.EnrichMealPhoto(context.Background(), PhotoInput{Image: []byte{0xFF, 0xD8, 0xFF}, Text: "lunch"}); err != nil {
		t.Fatalf("EnrichMealPhoto: %v", err)
	}
	if tokenCalls != 1 {
		t.Errorf("tokenCalls = %d, want 1 (cached)", tokenCalls)
	}

	// Advance past expiry buffer -> refreshes token.
	now = now.Add(35 * time.Second)
	ag := NewA2AClient(srv.URL+"/a2a", ts)
	ag.HTTPClient = srv.Client()
	card, err := ag.Card(context.Background())
	if err != nil || card["name"] != "Health by Mighty enrichment agent" {
		t.Fatalf("Card: %v %v", card, err)
	}
	res, err := ag.Send(context.Background(), A2ASendInput{Skill: "match-exercises", Data: map[string]any{"names": []string{"squat"}}})
	if err != nil || res["message"] == nil {
		t.Fatalf("Send: %v %v", res, err)
	}
	if tokenCalls != 2 {
		t.Errorf("tokenCalls = %d, want 2 (refreshed)", tokenCalls)
	}
}
