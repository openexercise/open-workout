// Package enrich is a thin, standard-library-only Go client for Health by Mighty's stateless B2B
// enrichment API (docs/openapi/enrich.yaml) and A2A 1.0 agents. It handles OAuth 2.1
// client_credentials token caching, multipart photo uploads, RFC 9457 problem errors and A2A
// JSON-RPC calls.
package enrich

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultBaseURL is Health by Mighty's production enrichment API origin.
	DefaultBaseURL = "https://health-api.runmighty.dev"
	// DefaultTokenURL is Health by Mighty's OAuth 2.1 token endpoint.
	DefaultTokenURL = "https://api.lifterclub.com/oauth/token"
	// DefaultScopes requests all B2B enrichment and catalogue matching scopes.
	DefaultScopes = "catalogue:match enrich:workouts enrich:meals"
)

// TokenSource returns a valid OAuth bearer access token.
type TokenSource interface {
	Token(ctx context.Context) (string, error)
}

// StaticToken wraps a fixed access token as a TokenSource.
type StaticToken string

// Token returns the static token string.
func (t StaticToken) Token(context.Context) (string, error) { return string(t), nil }

// ClientCredentialsConfig configures automatic OAuth 2.1 client_credentials authentication.
type ClientCredentialsConfig struct {
	ClientID     string
	ClientSecret string
	Scope        string       // defaults to DefaultScopes
	TokenURL     string       // defaults to DefaultTokenURL
	Resource     string       // defaults to DefaultBaseURL
	HTTPClient   *http.Client // defaults to http.DefaultClient
	Now          func() time.Time
}

// ClientCredentialsTokenSource fetches, caches and refreshes app tokens automatically.
type ClientCredentialsTokenSource struct {
	cfg ClientCredentialsConfig

	mu      sync.Mutex
	token   string
	expires time.Time
}

// NewClientCredentialsTokenSource returns a thread-safe cached OAuth 2.1 client_credentials source.
func NewClientCredentialsTokenSource(cfg ClientCredentialsConfig) *ClientCredentialsTokenSource {
	if cfg.Scope == "" {
		cfg.Scope = DefaultScopes
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = DefaultTokenURL
	}
	if cfg.Resource == "" {
		cfg.Resource = DefaultBaseURL
	}
	cfg.Resource = strings.TrimRight(cfg.Resource, "/")
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &ClientCredentialsTokenSource{cfg: cfg}
}

// Token returns a cached token or fetches a new one 30 seconds before expiry.
func (s *ClientCredentialsTokenSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && s.cfg.Now().Before(s.expires) {
		return s.token, nil
	}
	form := url.Values{
		"grant_type": {"client_credentials"},
		"scope":      {s.cfg.Scope},
		"resource":   {s.cfg.Resource},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(s.cfg.ClientID), url.QueryEscape(s.cfg.ClientSecret))
	res, err := s.cfg.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var tok struct {
		AccessToken      string `json:"access_token"`
		ExpiresIn        int    `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &tok)
	if res.StatusCode != http.StatusOK || tok.AccessToken == "" {
		code := tok.Error
		if code == "" {
			code = fmt.Sprintf("http_%d", res.StatusCode)
		}
		return "", &Error{Status: res.StatusCode, Code: code, Detail: tok.ErrorDescription}
	}
	s.token = tok.AccessToken
	ttl := max(10, tok.ExpiresIn-30)
	if tok.ExpiresIn <= 0 {
		ttl = 3570
	}
	s.expires = s.cfg.Now().Add(time.Duration(ttl) * time.Second)
	return s.token, nil
}

// Error is an RFC 9457 problem or OAuth bearer error returned by the API.
type Error struct {
	Status     int
	Code       string
	Detail     string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("%s (%d): %s", e.Code, e.Status, e.Detail)
	}
	return fmt.Sprintf("%s (%d)", e.Code, e.Status)
}

// HasCode reports whether err is an *Error with the given code.
func HasCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

// Client calls Health by Mighty's stateless B2B enrichment REST API.
type Client struct {
	BaseURL    string
	Tokens     TokenSource
	HTTPClient *http.Client
}

// New creates a Client with a fixed token or custom TokenSource.
func New(baseURL string, tokens TokenSource) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		Tokens:     tokens,
		HTTPClient: http.DefaultClient,
	}
}

// NewWithCredentials creates a Client configured with automatic OAuth 2.1 client_credentials auth.
func NewWithCredentials(baseURL string, cfg ClientCredentialsConfig) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if cfg.Resource == "" {
		cfg.Resource = strings.TrimRight(baseURL, "/")
	}
	c := New(baseURL, NewClientCredentialsTokenSource(cfg))
	if cfg.HTTPClient != nil {
		c.HTTPClient = cfg.HTTPClient
	}
	return c
}

// EnrichTextInput is the request for workout or routine text enrichment.
type EnrichTextInput struct {
	Text        string `json:"text"`
	Timezone    string `json:"timezone,omitempty"`
	DefaultUnit string `json:"default_unit,omitempty"`
}

// EnrichMealTextInput is the request for meal text enrichment.
type EnrichMealTextInput struct {
	Text     string `json:"text"`
	Timezone string `json:"timezone,omitempty"`
}

// PhotoInput holds image bytes for meal photo enrichment.
type PhotoInput struct {
	Image    []byte
	Filename string // default "meal.jpg"
	Text     string
	Timezone string
}

// FoodLabelInput holds panel (and optional front-of-pack) image bytes for nutrition label reading.
type FoodLabelInput struct {
	Image         []byte
	Filename      string // default "label.jpg"
	FrontImage    []byte
	FrontFilename string // default "front.jpg"
	Barcode       string
	Text          string
}

// MatchExercises matches 1 to 50 exercise names against the Open Exercise Catalogue (free).
func (c *Client) MatchExercises(ctx context.Context, names []string) (map[string]any, error) {
	return c.postJSON(ctx, "/v1/match", map[string]any{"names": names})
}

// MatchFoods matches 1 to 50 food names against the Open Food Catalogue and branded foods.
func (c *Client) MatchFoods(ctx context.Context, names []string) (map[string]any, error) {
	return c.postJSON(ctx, "/v1/match/foods", map[string]any{"names": names})
}

// EnrichWorkoutText parses a workout sentence into an Open Workout draft.
func (c *Client) EnrichWorkoutText(ctx context.Context, in EnrichTextInput) (map[string]any, error) {
	return c.postJSON(ctx, "/v1/enrich/workout-text", in)
}

// EnrichRoutineText parses a pasted training plan into draft routines.
func (c *Client) EnrichRoutineText(ctx context.Context, in EnrichTextInput) (map[string]any, error) {
	return c.postJSON(ctx, "/v1/enrich/routine-text", in)
}

// EnrichMealText parses a meal description into an Open Food Log draft.
func (c *Client) EnrichMealText(ctx context.Context, in EnrichMealTextInput) (map[string]any, error) {
	return c.postJSON(ctx, "/v1/enrich/meal-text", in)
}

// EnrichMealPhoto uploads a meal photo and optional words into an Open Food Log draft.
func (c *Client) EnrichMealPhoto(ctx context.Context, in PhotoInput) (map[string]any, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	name := in.Filename
	if name == "" {
		name = "meal.jpg"
	}
	fw, err := mw.CreateFormFile("image", name)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(in.Image); err != nil {
		return nil, err
	}
	if in.Text != "" {
		_ = mw.WriteField("text", in.Text)
	}
	if in.Timezone != "" {
		_ = mw.WriteField("timezone", in.Timezone)
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return c.do(ctx, http.MethodPost, "/v1/enrich/meal-photo", mw.FormDataContentType(), &buf)
}

// EnrichFoodLabel uploads a nutrition label photo (and optional front-of-pack photo) into a food draft.
func (c *Client) EnrichFoodLabel(ctx context.Context, in FoodLabelInput) (map[string]any, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	name := in.Filename
	if name == "" {
		name = "label.jpg"
	}
	fw, err := mw.CreateFormFile("image", name)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(in.Image); err != nil {
		return nil, err
	}
	if len(in.FrontImage) > 0 {
		fn := in.FrontFilename
		if fn == "" {
			fn = "front.jpg"
		}
		ffw, err := mw.CreateFormFile("front_image", fn)
		if err != nil {
			return nil, err
		}
		if _, err := ffw.Write(in.FrontImage); err != nil {
			return nil, err
		}
	}
	if in.Barcode != "" {
		_ = mw.WriteField("barcode", in.Barcode)
	}
	if in.Text != "" {
		_ = mw.WriteField("text", in.Text)
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return c.do(ctx, http.MethodPost, "/v1/enrich/food-label", mw.FormDataContentType(), &buf)
}

func (c *Client) postJSON(ctx context.Context, path string, payload any) (map[string]any, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, http.MethodPost, path, "application/json", bytes.NewReader(raw))
}

func (c *Client) do(ctx context.Context, method, path, contentType string, body io.Reader) (map[string]any, error) {
	tok, err := c.Tokens.Token(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var prob struct {
			Code             string `json:"code"`
			Detail           string `json:"detail"`
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
		}
		_ = json.Unmarshal(raw, &prob)
		code := prob.Code
		detail := prob.Detail
		if code == "" {
			code = prob.Error
			detail = prob.ErrorDescription
		}
		if code == "" {
			code = fmt.Sprintf("http_%d", res.StatusCode)
		}
		var retry time.Duration
		if sec, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && sec > 0 {
			retry = time.Duration(sec) * time.Second
		}
		return nil, &Error{Status: res.StatusCode, Code: code, Detail: detail, RetryAfter: retry}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}
