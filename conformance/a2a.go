package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	openworkout "github.com/openexercise/open-workout"
	"github.com/openexercise/open-workout/internal/ows"
)

// A2AChecks are the OWS A2A conformance script's steps, in the order they run.
var A2AChecks = []string{
	"card", "discovery", "log", "replay", "needs-confirmation", "answer", "cancel", "get-task", "read",
	"lookup", "records", "progress", "errors", "read-only",
}

// A2AProfileURI is the extension a compatible agent's card names, with its core skills in params.
const A2AProfileURI = "https://openworkout.dev/a2a/v0"

// A2AConfig says which A2A workout agent to check and as whom.
type A2AConfig struct {
	// URL is where the agent card is served from (its /.well-known/agent-card.json), such as
	// https://mcp.lifterclub.com/a2a/workouts. The JSON-RPC endpoint comes from the card.
	URL string
	// Token is a person's OAuth access token for the agent, with workouts:read and workouts:write.
	Token string
	// ReadOnlyToken is a workouts:read token for the same person. Without one, read-only is
	// skipped and the agent can't pass.
	ReadOnlyToken string
	// HTTPClient sends the requests; http.DefaultClient when nil.
	HTTPClient *http.Client
}

// A2AReport is every A2A check's outcome, in order.
type A2AReport struct {
	URL      string   `json:"url"`
	Endpoint string   `json:"endpoint,omitempty"`
	Results  []Result `json:"results"`
}

// Passed reports whether every check passed.
func (r A2AReport) Passed() bool {
	for _, res := range r.Results {
		if res.Status != Pass {
			return false
		}
	}
	return len(r.Results) == len(A2AChecks)
}

// A2ACoreSkills are the skills a compatible agent offers (a2a/README.md): those the published
// card's profile extension lists as core.
func A2ACoreSkills() ([]string, error) {
	var card struct {
		Capabilities struct {
			Extensions []struct {
				URI    string `json:"uri"`
				Params struct {
					CoreSkills []string `json:"core_skills"`
				} `json:"params"`
			} `json:"extensions"`
		} `json:"capabilities"`
	}
	if err := json.Unmarshal(openworkout.A2AProfile, &card); err != nil {
		return nil, fmt.Errorf("read the A2A profile: %w", err)
	}
	for _, e := range card.Capabilities.Extensions {
		if e.URI == A2AProfileURI {
			return e.Params.CoreSkills, nil
		}
	}
	return nil, errors.New("the A2A profile names no core skills")
}

// RunA2A checks an A2A agent against the OWS A2A profile's core as one person, over A2A 1.0
// JSON-RPC. A2A has no delete, so the logged workout stays in the person's log: use a test account.
func RunA2A(ctx context.Context, cfg A2AConfig) (A2AReport, error) {
	base, err := url.Parse(cfg.URL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return A2AReport{}, fmt.Errorf("agent URL %q: want an http or https URL", cfg.URL)
	}
	if cfg.Token == "" {
		return A2AReport{}, errors.New("no token: the script logs a workout, so it needs a token with workouts:write")
	}
	v, err := ows.NewValidatorFS(openworkout.Schemas)
	if err != nil {
		return A2AReport{}, err
	}
	core, err := A2ACoreSkills()
	if err != nil {
		return A2AReport{}, err
	}
	a := &a2aRunner{cfg: cfg, v: v, run: random(), core: core, today: time.Now().UTC().Format(time.DateOnly)}
	if a.client = cfg.HTTPClient; a.client == nil {
		a.client = http.DefaultClient
	}
	a.cardURL = strings.TrimRight(base.String(), "/") + "/.well-known/agent-card.json"
	report := A2AReport{URL: base.String()}
	steps := []func(context.Context) error{
		a.card, a.discovery, a.log, a.replay, a.needsConfirmation, a.answer, a.cancel, a.getTask, a.read,
		a.lookup, a.records, a.progress, a.errors, a.readOnly,
	}
	for i, step := range steps {
		res := Result{Name: A2AChecks[i], Status: Pass}
		if why := a.blocked(A2AChecks[i]); why != "" {
			res.Status, res.Detail = Skip, why
		} else if err := step(ctx); err != nil {
			res.Status, res.Detail = Fail, err.Error()
		}
		report.Results = append(report.Results, res)
		if A2AChecks[i] == "card" {
			report.Endpoint = a.endpoint
		}
	}
	return report, nil
}

type a2aRunner struct {
	cfg      A2AConfig
	client   *http.Client
	v        *ows.Validator
	run      string
	core     []string
	today    string
	cardURL  string
	endpoint string

	nextID     int
	logMsgID   string
	taskID     string
	workoutID  string
	entryID    string
	exerciseID string
	logData    map[string]any
	waiting    bool
}

func (a *a2aRunner) blocked(step string) string {
	if step != "card" && a.endpoint == "" {
		return "skipped: agent card did not name a JSON-RPC endpoint"
	}
	switch step {
	case "replay", "needs-confirmation", "get-task", "read":
		if a.taskID == "" {
			return "skipped: log did not create a task"
		}
	case "answer", "cancel":
		if !a.waiting {
			return "skipped: log did not pause in input-required"
		}
	case "read-only":
		if a.cfg.ReadOnlyToken == "" {
			return "skipped: no ReadOnlyToken supplied"
		}
	}
	return ""
}

func (a *a2aRunner) card(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.cardURL, nil)
	if err != nil {
		return err
	}
	res, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", a.cardURL, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", a.cardURL, res.StatusCode)
	}
	var card struct {
		SupportedInterfaces []struct {
			URL             string `json:"url"`
			ProtocolBinding string `json:"protocolBinding"`
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"supportedInterfaces"`
		Capabilities struct {
			Extensions []struct {
				URI    string `json:"uri"`
				Params struct {
					CoreSkills []string `json:"core_skills"`
				} `json:"params"`
			} `json:"extensions"`
		} `json:"capabilities"`
		Skills []struct {
			ID string `json:"id"`
		} `json:"skills"`
		SecuritySchemes map[string]struct {
			Type  string `json:"type"`
			Flows map[string]struct {
				Scopes map[string]string `json:"scopes"`
			} `json:"flows"`
		} `json:"securitySchemes"`
	}
	if err := json.Unmarshal(body, &card); err != nil {
		return fmt.Errorf("invalid agent card JSON: %w", err)
	}
	for _, iface := range card.SupportedInterfaces {
		if strings.EqualFold(iface.ProtocolBinding, "JSONRPC") && strings.HasPrefix(iface.ProtocolVersion, "1.") {
			a.endpoint = iface.URL
			break
		}
	}
	if a.endpoint == "" {
		return errors.New("agent card has no A2A 1.x JSONRPC supportedInterfaces entry")
	}
	var foundExt bool
	for _, e := range card.Capabilities.Extensions {
		if e.URI == A2AProfileURI {
			foundExt = true
			for _, c := range a.core {
				if !slices.Contains(e.Params.CoreSkills, c) {
					return fmt.Errorf("profile extension missing core skill %q", c)
				}
			}
		}
	}
	if !foundExt {
		return fmt.Errorf("agent card missing extension %s", A2AProfileURI)
	}
	skillIDs := make([]string, len(card.Skills))
	for i, s := range card.Skills {
		skillIDs[i] = s.ID
	}
	for _, c := range a.core {
		if !slices.Contains(skillIDs, c) {
			return fmt.Errorf("agent card missing skill %q", c)
		}
	}
	var hasRead, hasWrite bool
	for _, scheme := range card.SecuritySchemes {
		if scheme.Type != "oauth2" {
			continue
		}
		for _, flow := range scheme.Flows {
			if _, ok := flow.Scopes["workouts:read"]; ok {
				hasRead = true
			}
			if _, ok := flow.Scopes["workouts:write"]; ok {
				hasWrite = true
			}
		}
	}
	if !hasRead || !hasWrite {
		return errors.New("agent card OAuth security scheme must list workouts:read and workouts:write scopes")
	}
	return nil
}

func (a *a2aRunner) discovery(ctx context.Context) error {
	payload := `{"jsonrpc":"2.0","id":1,"method":"SendMessage","params":{"message":{"role":"ROLE_USER","messageId":"disc","parts":[{"text":"hi"}]}}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, strings.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("unauthenticated POST %s: status %d, want 401", a.endpoint, res.StatusCode)
	}
	if hdr := res.Header.Get("WWW-Authenticate"); !strings.Contains(hdr, "resource_metadata=") {
		return fmt.Errorf("401 WWW-Authenticate missing resource_metadata: %q", hdr)
	}
	return nil
}

func (a *a2aRunner) rpc(ctx context.Context, token, method string, params any) (map[string]any, error) {
	a.nextID++
	reqBody, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      a.nextID,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", "1.0")
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := a.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d: %s", method, res.StatusCode, strings.TrimSpace(string(raw)))
	}
	var env struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Code    int            `json:"code"`
			Message string         `json:"message"`
			Data    map[string]any `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("%s: decode JSON-RPC: %w", method, err)
	}
	if env.Error != nil {
		return nil, fmt.Errorf("%s: RPC error %d: %s", method, env.Error.Code, env.Error.Message)
	}
	return env.Result, nil
}

func (a *a2aRunner) send(ctx context.Context, token, msgID, taskID string, meta map[string]any, parts ...map[string]any) (map[string]any, error) {
	msg := map[string]any{
		"role":      "ROLE_USER",
		"messageId": msgID,
		"parts":     parts,
	}
	if taskID != "" {
		msg["taskId"] = taskID
	}
	if len(meta) > 0 {
		msg["metadata"] = meta
	}
	return a.rpc(ctx, token, "SendMessage", map[string]any{"message": msg})
}

func (a *a2aRunner) log(ctx context.Context) error {
	a.logMsgID = "ows-a2a-log-" + a.run
	a.logData = map[string]any{
		"date": a.today,
		"exercises": []any{
			map[string]any{
				"text": "Zzxq Unmatched Conformance Lift " + a.run,
				"sets": []any{
					map[string]any{"reps": 5, "load": map[string]any{"value": 60, "unit": "kg"}},
				},
			},
		},
	}
	res, err := a.send(ctx, a.cfg.Token, a.logMsgID, "", map[string]any{"skill": "log-workout"}, map[string]any{"data": a.logData})
	if err != nil {
		return err
	}
	task, ok := res["task"].(map[string]any)
	if !ok {
		return fmt.Errorf("log-workout returned no task: %v", res)
	}
	a.taskID, _ = task["id"].(string)
	if a.taskID == "" {
		return errors.New("log-workout task has no id")
	}
	workoutDoc, err := extractWorkoutArtifact(task)
	if err != nil {
		return err
	}
	raw, _ := json.Marshal(workoutDoc)
	if problems := a.v.Validate(raw); len(problems) > 0 {
		return fmt.Errorf("logged workout fails OWS schema: %v", problems)
	}
	a.workoutID, _ = workoutDoc["id"].(string)
	if a.workoutID == "" {
		return errors.New("logged workout has no id")
	}
	status, _ := task["status"].(map[string]any)
	state, _ := status["state"].(string)
	if state == "TASK_STATE_INPUT_REQUIRED" {
		a.waiting = true
	}
	return nil
}

func (a *a2aRunner) replay(ctx context.Context) error {
	res, err := a.send(ctx, a.cfg.Token, a.logMsgID, "", map[string]any{"skill": "log-workout"}, map[string]any{"data": a.logData})
	if err != nil {
		return err
	}
	task, ok := res["task"].(map[string]any)
	if !ok {
		return errors.New("replay returned no task")
	}
	workoutDoc, err := extractWorkoutArtifact(task)
	if err != nil {
		return err
	}
	if id, _ := workoutDoc["id"].(string); id != a.workoutID {
		return fmt.Errorf("replayed workout id = %q, want %q", id, a.workoutID)
	}
	return nil
}

func (a *a2aRunner) needsConfirmation(ctx context.Context) error {
	if !a.waiting {
		return errors.New("unmatched exercise did not pause task in TASK_STATE_INPUT_REQUIRED")
	}
	res, err := a.rpc(ctx, a.cfg.Token, "GetTask", map[string]any{"id": a.taskID})
	if err != nil {
		return err
	}
	status, _ := res["status"].(map[string]any)
	msg, _ := status["message"].(map[string]any)
	parts, _ := msg["parts"].([]any)
	for _, p := range parts {
		pm, _ := p.(map[string]any)
		d, _ := pm["data"].(map[string]any)
		if d == nil {
			continue
		}
		nc, _ := d["needs_confirmation"].([]any)
		if len(nc) > 0 {
			first, _ := nc[0].(map[string]any)
			a.entryID, _ = first["entry_id"].(string)
			if a.entryID != "" {
				return nil
			}
		}
	}
	return errors.New("input-required status message missing needs_confirmation with entry_id")
}

func (a *a2aRunner) answer(ctx context.Context) error {
	// Send a bogus confirmation; the task must stay in input-required.
	res, err := a.send(ctx, a.cfg.Token, "ows-a2a-bad-ans-"+a.run, a.taskID, nil, map[string]any{
		"data": map[string]any{"confirmations": []any{map[string]any{"entry_id": a.entryID, "exercise_id": "oec:does-not-exist-" + a.run}}},
	})
	if err != nil {
		return err
	}
	task, _ := res["task"].(map[string]any)
	status, _ := task["status"].(map[string]any)
	if state, _ := status["state"].(string); state != "TASK_STATE_INPUT_REQUIRED" {
		return fmt.Errorf("wrong confirmation moved task to %q, want TASK_STATE_INPUT_REQUIRED", state)
	}
	return nil
}

func (a *a2aRunner) cancel(ctx context.Context) error {
	res, err := a.rpc(ctx, a.cfg.Token, "CancelTask", map[string]any{"id": a.taskID})
	if err != nil {
		return err
	}
	status, _ := res["status"].(map[string]any)
	if state, _ := status["state"].(string); state != "TASK_STATE_CANCELED" {
		return fmt.Errorf("CancelTask state = %q, want TASK_STATE_CANCELED", state)
	}
	return nil
}

func (a *a2aRunner) getTask(ctx context.Context) error {
	res, err := a.rpc(ctx, a.cfg.Token, "GetTask", map[string]any{"id": a.taskID})
	if err != nil {
		return err
	}
	if id, _ := res["id"].(string); id != a.taskID {
		return fmt.Errorf("GetTask id = %q, want %q", id, a.taskID)
	}
	return nil
}

func (a *a2aRunner) read(ctx context.Context) error {
	res, err := a.send(ctx, a.cfg.Token, "ows-a2a-read-"+a.run, "", map[string]any{"skill": "get-workouts"}, map[string]any{
		"data": map[string]any{"from": a.today, "to": a.today},
	})
	if err != nil {
		return err
	}
	msg, ok := res["message"].(map[string]any)
	if !ok {
		return fmt.Errorf("get-workouts returned no message: %v", res)
	}
	parts, _ := msg["parts"].([]any)
	for _, p := range parts {
		pm, _ := p.(map[string]any)
		d, _ := pm["data"].(map[string]any)
		if d != nil && d["id"] == a.workoutID {
			raw, _ := json.Marshal(d)
			if problems := a.v.Validate(raw); len(problems) > 0 {
				return fmt.Errorf("get-workouts workout invalid: %v", problems)
			}
			return nil
		}
	}
	return fmt.Errorf("get-workouts did not include logged workout %s", a.workoutID)
}

func (a *a2aRunner) lookup(ctx context.Context) error {
	res, err := a.send(ctx, a.cfg.Token, "ows-a2a-lookup-"+a.run, "", map[string]any{"skill": "exercise-lookup"}, map[string]any{
		"data": map[string]any{"query": "bench", "limit": 5},
	})
	if err != nil {
		return err
	}
	msg, ok := res["message"].(map[string]any)
	if !ok {
		return fmt.Errorf("exercise-lookup returned no message: %v", res)
	}
	parts, _ := msg["parts"].([]any)
	for _, p := range parts {
		pm, _ := p.(map[string]any)
		d, _ := pm["data"].(map[string]any)
		if d != nil {
			if exs, ok := d["exercises"].([]any); ok {
				if len(exs) > 0 {
					if first, ok := exs[0].(map[string]any); ok {
						a.exerciseID, _ = first["id"].(string)
					}
				}
				return nil
			}
		}
	}
	return errors.New("exercise-lookup message missing exercises data part")
}

func (a *a2aRunner) records(ctx context.Context) error {
	res, err := a.send(ctx, a.cfg.Token, "ows-a2a-records-"+a.run, "", map[string]any{"skill": "personal-records"}, map[string]any{
		"data": map[string]any{},
	})
	if err != nil {
		return err
	}
	if _, ok := res["message"].(map[string]any); !ok {
		return fmt.Errorf("personal-records returned no message: %v", res)
	}
	return nil
}

func (a *a2aRunner) progress(ctx context.Context) error {
	ex := a.exerciseID
	if ex == "" {
		ex = "oec:barbell-bench-press"
	}
	res, err := a.send(ctx, a.cfg.Token, "ows-a2a-progress-"+a.run, "", map[string]any{"skill": "exercise-progress"}, map[string]any{
		"data": map[string]any{"exercise": ex, "metric": "e1rm"},
	})
	if err != nil {
		return err
	}
	if _, ok := res["message"].(map[string]any); !ok {
		return fmt.Errorf("exercise-progress returned no message: %v", res)
	}
	return nil
}

func (a *a2aRunner) errors(ctx context.Context) error {
	res, err := a.send(ctx, a.cfg.Token, "ows-a2a-err-"+a.run, "", map[string]any{"skill": "log-workout"}, map[string]any{
		"data": map[string]any{"exercises": []any{}},
	})
	if err != nil {
		return err
	}
	task, _ := res["task"].(map[string]any)
	status, _ := task["status"].(map[string]any)
	if state, _ := status["state"].(string); state != "TASK_STATE_REJECTED" {
		return fmt.Errorf("empty workout state = %q, want TASK_STATE_REJECTED", state)
	}
	if code := extractErrorCode(status["message"]); code != "nothing_to_log" && code != "invalid_input" {
		return fmt.Errorf("empty workout error code = %q, want nothing_to_log or invalid_input", code)
	}
	return nil
}

func (a *a2aRunner) readOnly(ctx context.Context) error {
	// Read works.
	if _, err := a.send(ctx, a.cfg.ReadOnlyToken, "ows-a2a-ro-read-"+a.run, "", map[string]any{"skill": "get-workouts"}, map[string]any{
		"data": map[string]any{"from": a.today, "to": a.today},
	}); err != nil {
		return fmt.Errorf("read-only get-workouts failed: %w", err)
	}
	// Write is rejected with insufficient_scope.
	res, err := a.send(ctx, a.cfg.ReadOnlyToken, "ows-a2a-ro-write-"+a.run, "", map[string]any{"skill": "log-workout"}, map[string]any{
		"data": a.logData,
	})
	if err != nil {
		return err
	}
	task, _ := res["task"].(map[string]any)
	status, _ := task["status"].(map[string]any)
	if state, _ := status["state"].(string); state != "TASK_STATE_REJECTED" {
		return fmt.Errorf("read-only log-workout state = %q, want TASK_STATE_REJECTED", state)
	}
	if code := extractErrorCode(status["message"]); code != "insufficient_scope" {
		return fmt.Errorf("read-only log-workout error code = %q, want insufficient_scope", code)
	}
	return nil
}

func extractWorkoutArtifact(task map[string]any) (map[string]any, error) {
	arts, _ := task["artifacts"].([]any)
	for _, raw := range arts {
		art, _ := raw.(map[string]any)
		if art["artifactId"] != "workout" {
			continue
		}
		parts, _ := art["parts"].([]any)
		for _, p := range parts {
			pm, _ := p.(map[string]any)
			d, _ := pm["data"].(map[string]any)
			if d != nil && d["exercises"] != nil {
				return d, nil
			}
		}
	}
	return nil, errors.New("task has no workout artifact with an Open Workout document")
}

func extractErrorCode(msg any) string {
	m, _ := msg.(map[string]any)
	parts, _ := m["parts"].([]any)
	for _, p := range parts {
		pm, _ := p.(map[string]any)
		d, _ := pm["data"].(map[string]any)
		if e, _ := d["error"].(map[string]any); e != nil {
			if c, _ := e["code"].(string); c != "" {
				return c
			}
		}
	}
	return ""
}
