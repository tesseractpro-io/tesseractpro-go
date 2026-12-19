package mockapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// APIKey is the only key the mock server accepts.
const APIKey = "tpro_mockmockmockmockmockmockmockmockmockmockmoc" //nolint:gosec // a fake key the mock accepts

// Server is a mock of the REST API. Unhandled operations answer with the
// fixture of their success response; Handle overrides an operation.
type Server struct {
	// URL is the base URL including /v1, for tesseractpro.WithBaseURL.
	URL      string
	Contract *Contract

	t        testing.TB
	srv      *httptest.Server
	realtime *RealtimeServer

	mu       sync.Mutex
	handlers map[string]Handler
	requests []*Request
}

// Request is a request the server received.
type Request struct {
	Op         *Operation
	HTTP       *http.Request
	Body       []byte
	PathParams map[string]string
}

// Response is what a Handler answers.
type Response struct {
	Status int
	Header http.Header
	// Body is marshalled as JSON; nil for no body.
	Body any
	// Raw, when set, is sent as is with ContentType and is not checked
	// against the contract, like a response of a proxy in front of the API.
	Raw         []byte
	ContentType string
}

// Handler answers one request.
type Handler func(r *Request) Response

// New starts a mock server that is closed when the test ends. Requests and
// responses that do not match the contract fail t.
func New(t testing.TB) *Server {
	t.Helper()
	c, err := LoadContract()
	if err != nil {
		t.Fatalf("mockapi: loading contract: %v", err)
	}
	s := &Server{Contract: c, t: t, handlers: map[string]Handler{}}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	s.URL = s.srv.URL + "/v1"
	t.Cleanup(s.srv.Close)
	return s
}

// AttachRealtime makes createRealtimeToken issue tokens for rt.
func (s *Server) AttachRealtime(rt *RealtimeServer) {
	s.mu.Lock()
	s.realtime = rt
	s.mu.Unlock()
}

// Handle sets the handler of an operation.
func (s *Server) Handle(operationID string, h Handler) {
	if s.Contract.Operation(operationID) == nil {
		s.t.Fatalf("mockapi: unknown operation %q", operationID)
	}
	s.mu.Lock()
	s.handlers[operationID] = h
	s.mu.Unlock()
}

// Requests returns the requests received for an operation; all requests
// when operationID is empty.
func (s *Server) Requests(operationID string) []*Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*Request
	for _, r := range s.requests {
		if operationID == "" || r.Op.ID == operationID {
			out = append(out, r)
		}
	}
	return out
}

func (s *Server) serve(w http.ResponseWriter, hr *http.Request) {
	rel, ok := strings.CutPrefix(hr.URL.EscapedPath(), "/v1")
	op, pathParams := s.Contract.match(hr.Method, rel)
	if !ok || op == nil {
		s.t.Errorf("mockapi: no operation for %s %s", hr.Method, hr.URL.Path)
		s.write(w, nil, Problem(http.StatusNotFound, "not-found"))
		return
	}
	body, _ := io.ReadAll(hr.Body)
	req := &Request{Op: op, HTTP: hr, Body: body, PathParams: pathParams}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	h := s.handlers[op.ID]
	s.mu.Unlock()

	if hr.Header.Get("Authorization") != "Bearer "+APIKey {
		s.write(w, op, Problem(http.StatusUnauthorized, "invalid-api-key"))
		return
	}
	if err := s.checkRequest(req); err != nil {
		s.t.Errorf("mockapi: %s: request does not match the contract: %v", op.ID, err)
		s.write(w, op, Problem(http.StatusBadRequest, "invalid-request"))
		return
	}
	if h == nil {
		h = s.defaultHandler
	}
	s.write(w, op, h(req))
}

// checkRequest validates parameters and body against the operation.
func (s *Server) checkRequest(r *Request) error {
	query := r.HTTP.URL.Query()
	known := map[string]bool{}
	for _, p := range r.Op.Params {
		var raw []string
		switch p.In {
		case "path":
			raw = []string{r.PathParams[p.Name]}
		case "query":
			known[p.Name] = true
			raw = query[p.Name]
		case "header":
			if v := r.HTTP.Header.Get(p.Name); v != "" {
				raw = []string{v}
			}
		}
		if len(raw) == 0 {
			if p.Required {
				return fmt.Errorf("missing required %s parameter %q", p.In, p.Name)
			}
			continue
		}
		v, err := paramValue(p, raw)
		if err != nil {
			return fmt.Errorf("%s parameter %q: %w", p.In, p.Name, err)
		}
		if err := s.Contract.ValidateValue(p.Schema, v); err != nil {
			return fmt.Errorf("%s parameter %q: %w", p.In, p.Name, err)
		}
	}
	for name := range query {
		if !known[name] {
			return fmt.Errorf("unknown query parameter %q", name)
		}
	}
	switch {
	case r.Op.Body == "" && len(r.Body) > 0:
		return fmt.Errorf("unexpected request body")
	case r.Op.Body != "" && len(r.Body) == 0 && r.Op.BodyRequired:
		return fmt.Errorf("missing request body")
	case r.Op.Body != "" && len(r.Body) > 0:
		if ct := r.HTTP.Header.Get("Content-Type"); ct != "application/json" {
			return fmt.Errorf("content type %q, want application/json", ct)
		}
		if err := s.Contract.Validate(r.Op.Body, r.Body); err != nil {
			return fmt.Errorf("body: %w", err)
		}
	}
	return nil
}

func paramValue(p Param, raw []string) (any, error) {
	switch p.Type {
	case "integer":
		return strconv.ParseInt(raw[0], 10, 64)
	case "boolean":
		return strconv.ParseBool(raw[0])
	case "array":
		if !p.Explode {
			raw = strings.Split(strings.Join(raw, ","), ",")
		}
		out := make([]any, len(raw))
		for i, v := range raw {
			out[i] = v
		}
		return out, nil
	}
	if len(raw) > 1 {
		return nil, fmt.Errorf("repeated %d times", len(raw))
	}
	return raw[0], nil
}

// write sends resp after checking it against the operation's responses.
func (s *Server) write(w http.ResponseWriter, op *Operation, resp Response) {
	if resp.Raw != nil {
		for k, v := range resp.Header {
			w.Header()[k] = v
		}
		w.Header().Set("Content-Type", resp.ContentType)
		w.WriteHeader(resp.Status)
		_, _ = w.Write(resp.Raw)
		return
	}
	var body []byte
	if resp.Body != nil {
		var err error
		if body, err = json.Marshal(resp.Body); err != nil {
			s.t.Errorf("mockapi: encoding response: %v", err)
		}
	}
	ct := "application/json"
	if op != nil {
		rs, ok := op.Responses[strconv.Itoa(resp.Status)]
		switch {
		case !ok:
			s.t.Errorf("mockapi: %s: status %d is not declared", op.ID, resp.Status)
		case rs.Schema == "" && body != nil:
			s.t.Errorf("mockapi: %s: status %d has no body", op.ID, resp.Status)
		case rs.Schema != "":
			ct = rs.ContentType
			if err := s.Contract.Validate(rs.Schema, body); err != nil {
				s.t.Errorf("mockapi: %s: %d response does not match the contract: %v", op.ID, resp.Status, err)
			}
		}
	}
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	if w.Header().Get("Request-Id") == "" {
		w.Header().Set("Request-Id", "req_mock")
	}
	if body != nil {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(resp.Status)
	_, _ = w.Write(body)
}

// defaultHandler answers with the fixture of the first success response.
func (s *Server) defaultHandler(r *Request) Response {
	for _, status := range []string{"200", "201", "204"} {
		rs, ok := r.Op.Responses[status]
		if !ok {
			continue
		}
		code, _ := strconv.Atoi(status)
		resp := Response{Status: code, Header: http.Header{}}
		for _, h := range rs.Headers {
			switch h {
			case "ETag":
				resp.Header.Set("ETag", `"d1766052902418000"`)
			case "Location":
				resp.Header.Set("Location", "/v1/drawings/0c4d2a1b-6e8f-4a0b-9c1d-2e3f4a5b6c7d")
			case "RateLimit-Limit":
				resp.Header.Set(h, "600")
			case "RateLimit-Remaining":
				resp.Header.Set(h, "599")
			case "RateLimit-Reset":
				resp.Header.Set(h, "1")
			}
		}
		if rs.Schema == "" {
			return resp
		}
		if r.Op.ID == "createRealtimeToken" {
			s.mu.Lock()
			rt := s.realtime
			s.mu.Unlock()
			if rt != nil {
				resp.Body = rt.TokenResponse()
				return resp
			}
		}
		var v any
		if err := s.fixtureFor(r.Op, status, &v); err != nil {
			s.t.Errorf("mockapi: %s: %v", r.Op.ID, err)
		}
		resp.Body = v
		return resp
	}
	s.t.Errorf("mockapi: %s has no success response", r.Op.ID)
	return Problem(http.StatusInternalServerError, "internal")
}

// fixtureFor loads the fixture named after the schema the success response
// references.
func (s *Server) fixtureFor(op *Operation, status string, v any) error {
	node := s.Contract.OpenAPI["paths"].(map[string]any)[op.Path].(map[string]any)[strings.ToLower(op.Method)].(map[string]any)
	content := node["responses"].(map[string]any)[status].(map[string]any)["content"].(map[string]any)
	for _, media := range content {
		ref, _ := media.(map[string]any)["schema"].(map[string]any)["$ref"].(string)
		name := ref[strings.LastIndex(ref, "/")+1:]
		raw, err := Fixture(name)
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, v)
	}
	return fmt.Errorf("no content")
}

// JSON is a response with a JSON body and optional header pairs.
func JSON(status int, body any, header ...string) Response {
	h := http.Header{}
	for i := 0; i+1 < len(header); i += 2 {
		h.Set(header[i], header[i+1])
	}
	return Response{Status: status, Header: h, Body: body}
}

// FixtureBody decodes spec/fixtures/<name>.json for use as a response body.
func FixtureBody(t testing.TB, name string) map[string]any {
	t.Helper()
	raw, err := Fixture(name)
	if err != nil {
		t.Fatalf("mockapi: %v", err)
	}
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("mockapi: fixture %s: %v", name, err)
	}
	return v
}

// Problem is a problem response with the given code. Extra fields (such as
// "scope" or "errors") come in key-value pairs; header pairs go in a
// trailing http.Header.
func Problem(status int, code string, fields ...any) Response {
	p := map[string]any{
		"type":       "https://api.tesseractpro.io/problems/" + code,
		"title":      code,
		"status":     status,
		"code":       code,
		"request_id": "req_mock",
	}
	h := http.Header{}
	for i := 0; i < len(fields); i++ {
		if hh, ok := fields[i].(http.Header); ok {
			for k, v := range hh {
				h[k] = v
			}
			continue
		}
		if i+1 < len(fields) {
			p[fields[i].(string)] = fields[i+1]
			i++
		}
	}
	return Response{Status: status, Header: h, Body: p}
}
