package enrich

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
)

// A2AClient is a thin A2A 1.0 JSON-RPC client for Health by Mighty's B2B enrichment, nutrition and
// workout A2A agents.
type A2AClient struct {
	EndpointURL string
	Tokens      TokenSource
	HTTPClient  *http.Client

	nextID atomic.Int64
}

// NewA2AClient creates an A2A 1.0 client for endpointURL (e.g. https://health-api.runmighty.dev/a2a).
func NewA2AClient(endpointURL string, tokens TokenSource) *A2AClient {
	return &A2AClient{
		EndpointURL: strings.TrimRight(endpointURL, "/"),
		Tokens:      tokens,
		HTTPClient:  http.DefaultClient,
	}
}

// A2ARawFile is a binary attachment (e.g. a meal or nutrition label photo) sent as an A2A raw part.
type A2ARawFile struct {
	Bytes     []byte
	MediaType string
	Filename  string
}

// A2ASendInput describes a message sent via SendMessage.
type A2ASendInput struct {
	Skill     string
	Text      string
	Data      map[string]any
	Files     []A2ARawFile
	TaskID    string
	MessageID string
	Metadata  map[string]any
}

// Card fetches the agent's discovery card (/.well-known/agent-card.json).
func (a *A2AClient) Card(ctx context.Context) (map[string]any, error) {
	u, err := url.Parse(a.EndpointURL)
	if err != nil {
		return nil, err
	}
	cardURL := a.EndpointURL + "/.well-known/agent-card.json"
	if u.Path == "/a2a" {
		cardURL = u.Scheme + "://" + u.Host + "/.well-known/agent-card.json"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cardURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := a.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, &Error{Status: res.StatusCode, Code: fmt.Sprintf("http_%d", res.StatusCode), Detail: strings.TrimSpace(string(raw))}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Send calls A2A 1.0 SendMessage and returns the JSON-RPC result object (containing "task" or "message").
func (a *A2AClient) Send(ctx context.Context, in A2ASendInput) (map[string]any, error) {
	var parts []map[string]any
	if in.Text != "" {
		parts = append(parts, map[string]any{"text": in.Text})
	}
	if in.Data != nil {
		parts = append(parts, map[string]any{"data": in.Data})
	}
	for _, f := range in.Files {
		part := map[string]any{
			"raw":       base64.StdEncoding.EncodeToString(f.Bytes),
			"mediaType": f.MediaType,
		}
		if f.Filename != "" {
			part["filename"] = f.Filename
		}
		parts = append(parts, part)
	}
	meta := map[string]any{}
	for k, v := range in.Metadata {
		meta[k] = v
	}
	if in.Skill != "" {
		meta["skill"] = in.Skill
	}
	msgID := in.MessageID
	if msgID == "" {
		var b [16]byte
		_, _ = rand.Read(b[:])
		msgID = hex.EncodeToString(b[:])
	}
	msg := map[string]any{
		"role":      "ROLE_USER",
		"messageId": msgID,
		"parts":     parts,
	}
	if in.TaskID != "" {
		msg["taskId"] = in.TaskID
	}
	if len(meta) > 0 {
		msg["metadata"] = meta
	}
	return a.rpc(ctx, "SendMessage", map[string]any{"message": msg})
}

// GetTask reads a task by ID.
func (a *A2AClient) GetTask(ctx context.Context, taskID string) (map[string]any, error) {
	return a.rpc(ctx, "GetTask", map[string]any{"id": taskID})
}

// CancelTask cancels a waiting task by ID.
func (a *A2AClient) CancelTask(ctx context.Context, taskID string) (map[string]any, error) {
	return a.rpc(ctx, "CancelTask", map[string]any{"id": taskID})
}

// ConfirmWorkout answers a workout input-required task with exercise confirmations.
func (a *A2AClient) ConfirmWorkout(ctx context.Context, taskID string, confirmations []map[string]string) (map[string]any, error) {
	return a.Send(ctx, A2ASendInput{TaskID: taskID, Data: map[string]any{"confirmations": confirmations}})
}

// ConfirmMeal answers a nutrition input-required task with food confirmations.
func (a *A2AClient) ConfirmMeal(ctx context.Context, taskID string, confirmations []map[string]string) (map[string]any, error) {
	return a.Send(ctx, A2ASendInput{TaskID: taskID, Data: map[string]any{"confirmations": confirmations}})
}

func (a *A2AClient) rpc(ctx context.Context, method string, params map[string]any) (map[string]any, error) {
	tok, err := a.Tokens.Token(ctx)
	if err != nil {
		return nil, err
	}
	rawReq, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      a.nextID.Add(1),
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.EndpointURL, bytes.NewReader(rawReq))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := a.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var env struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    struct {
				Code string `json:"code"`
			} `json:"data"`
		} `json:"error"`
	}
	_ = json.Unmarshal(raw, &env)
	if res.StatusCode != http.StatusOK || env.Error != nil {
		code := fmt.Sprintf("http_%d", res.StatusCode)
		detail := strings.TrimSpace(string(raw))
		if env.Error != nil {
			if env.Error.Data.Code != "" {
				code = env.Error.Data.Code
			}
			detail = env.Error.Message
		}
		return nil, &Error{Status: res.StatusCode, Code: code, Detail: detail}
	}
	return env.Result, nil
}

func (a *A2AClient) httpClient() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return http.DefaultClient
}
