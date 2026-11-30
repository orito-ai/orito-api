package conformance

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/orito-ai/orito-api/internal/model"
)

// The credentials and issuer every session uses. Placeholders: nothing real.
const (
	ClientID     = "client-1"
	ClientSecret = "secret-1"
	TenantID     = "tenant-1"
	Issuer       = "https://issuer.example.test"
	// DefaultToken is what the default token exchange mints.
	DefaultToken = "tok-1"
	// defaultLifetime is the default token's expires_in, in seconds.
	defaultLifetime = 3600
)

// Paths under a session's prefix.
const (
	pathToken = "token"
	pathJWKS  = "jwks.json"
)

// Server is the mock Orito server. Each session plays one case.
type Server struct {
	cases    map[string]*Case
	ids      []string
	keys     keys
	contract *model.Contract

	// profiles and now are set on a live server (NewLiveServer): sessions
	// then use a profile's settings, and their clock starts at now.
	profiles map[string]Profile
	now      func() time.Time

	// results, when set, gets one JSON line per session report: the case
	// and its failures (RecordResults).
	results   io.Writer
	resultsMu sync.Mutex

	mu       sync.Mutex
	sessions map[string]*session
	next     int
}

type session struct {
	mu        sync.Mutex
	c         *Case
	exchanges []*exchangeState
	failures  []string
	reported  map[int]bool
}

type exchangeState struct {
	ex   Exchange
	left int
}

// NewServer builds a mock serving cases, with headers and other wire values
// from contract.
func NewServer(cases []*Case, contract *model.Contract) (*Server, error) {
	k, err := newKeys()
	if err != nil {
		return nil, err
	}
	s := &Server{cases: map[string]*Case{}, keys: k, contract: contract, sessions: map[string]*session{}}
	for _, c := range cases {
		s.cases[c.ID] = c
		s.ids = append(s.ids, c.ID)
	}
	return s, nil
}

// Handler serves the control API under /_conformance/ and each session's
// traffic under /s/<session>/.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /_conformance/cases", s.listCases)
	mux.HandleFunc("POST /_conformance/sessions", s.startSession)
	mux.HandleFunc("POST /_conformance/sessions/{id}/steps/{step}", s.reportStep)
	mux.HandleFunc("GET /_conformance/sessions/{id}/report", s.report)
	mux.HandleFunc("/s/{id}/{rest...}", s.serveSDK)
	return mux
}

func (s *Server) listCases(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"cases": s.ids})
}

// startSession begins playing a case and tells the runner how to build its
// client and what to call.
func (s *Server) startSession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Case string `json:"case"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	c, ok := s.cases[req.Case]
	if !ok {
		http.Error(w, "unknown case "+strconv.Quote(req.Case), http.StatusNotFound)
		return
	}

	s.mu.Lock()
	s.next++
	id := "s" + strconv.Itoa(s.next)
	s.mu.Unlock()

	// A mock session points the client at the mock itself; a live one at the
	// deployment the case's profile names.
	base := "http://" + r.Host + "/s/" + id
	p := Profile{
		BaseURL: base, TokenURL: base + "/" + pathToken, JWKSURL: base + "/" + pathJWKS,
		Issuer: Issuer, ClientID: ClientID, ClientSecret: ClientSecret, TenantID: TenantID,
	}
	clock := c.Clock
	if s.profiles != nil {
		p = s.profiles[c.Client.Profile]
		// Whole seconds, as the embedded cases use: some runtimes parse only
		// three or six fractional digits, and RFC 3339 output drops zeros.
		clock = s.now().UTC().Truncate(time.Second)
	}

	steps := make([]map[string]any, len(c.Steps))
	now := clock
	usesJWKS := false
	for i, st := range c.Steps {
		if st.AdvanceClock != 0 {
			now = now.Add(time.Duration(st.AdvanceClock))
			steps[i] = map[string]any{"advanceClockMs": time.Duration(st.AdvanceClock).Milliseconds()}
			continue
		}
		args, err := s.keys.resolveTokens(st.Args, now, p.Issuer, p.ClientID, s.contract)
		if err != nil {
			http.Error(w, fmt.Sprintf("step %d: %v", i, err), http.StatusInternalServerError)
			return
		}
		if args == nil {
			args = map[string]any{}
		}
		steps[i] = map[string]any{"call": st.Call, "args": args}
		usesJWKS = usesJWKS || strings.HasPrefix(st.Call, "verifyUserInfo")
	}

	sess := &session{c: c, reported: map[int]bool{}}
	hasToken, hasJWKS := false, false
	for _, e := range c.Exchanges {
		hasToken = hasToken || e.Token != nil
		hasJWKS = hasJWKS || e.JWKS != nil
		sess.exchanges = append(sess.exchanges, &exchangeState{ex: e, left: e.Times})
	}
	// The default token and key set exchanges, which a case may leave unused.
	// A live session has none: the deployment answers.
	if !hasToken && s.profiles == nil {
		sess.exchanges = append(sess.exchanges, &exchangeState{ex: Exchange{Token: &Match{}, Times: 1, optional: true}, left: 1})
	}
	if !hasJWKS && usesJWKS && s.profiles == nil {
		sess.exchanges = append(sess.exchanges, &exchangeState{ex: Exchange{JWKS: &Match{}, Times: 1, optional: true}, left: 1})
	}

	s.mu.Lock()
	s.sessions[id] = sess
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"session":      id,
		"baseUrl":      p.BaseURL,
		"tokenUrl":     p.TokenURL,
		"jwksUrl":      p.JWKSURL,
		"issuer":       p.Issuer,
		"clientId":     p.ClientID,
		"clientSecret": p.ClientSecret,
		"tenantId":     p.TenantID,
		"case": map[string]any{
			"id":          c.ID,
			"description": c.Description,
			"clock":       clock.UTC().Format(time.RFC3339Nano),
			"maxAttempts": c.Client.MaxAttempts,
			"scopes":      c.Client.Scopes,
			"steps":       steps,
		},
	})
}

func (s *Server) session(w http.ResponseWriter, id string) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[id]
	if !ok {
		http.Error(w, "unknown session "+strconv.Quote(id), http.StatusNotFound)
	}
	return sess
}

// reportStep compares a call's outcome, as the runner normalized it, with
// what the case expects.
func (s *Server) reportStep(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r.PathValue("id"))
	if sess == nil {
		return
	}
	n, err := strconv.Atoi(r.PathValue("step"))
	if err != nil || n < 0 || n >= len(sess.c.Steps) || sess.c.Steps[n].Call == "" {
		http.Error(w, "not a call step: "+r.PathValue("step"), http.StatusBadRequest)
		return
	}
	var got struct {
		Result   any     `json:"result"`
		Error    any     `json:"error"`
		SleepsMs []int64 `json:"sleepsMs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	st := sess.c.Steps[n]
	exp := st.Expect
	var diffs []string
	switch {
	case exp.Error != nil && got.Error == nil:
		diffs = append(diffs, "want an error, got result "+show(got.Result))
	case exp.Error != nil:
		diffs = Compare(exp.Error, got.Error, exp.Exact)
	case got.Error != nil:
		diffs = append(diffs, "want a result, got error "+show(got.Error))
	default:
		diffs = Compare(exp.Result, got.Result, exp.Exact)
	}
	if exp.Sleeps != nil {
		want := make([]int64, len(exp.Sleeps))
		for i, d := range exp.Sleeps {
			want[i] = time.Duration(d).Milliseconds()
		}
		if show(want) != show(nonNil(got.SleepsMs)) {
			diffs = append(diffs, fmt.Sprintf("sleeps: want %v ms, got %v ms", want, got.SleepsMs))
		}
	}

	sess.mu.Lock()
	sess.reported[n] = true
	for _, d := range diffs {
		sess.failures = append(sess.failures, fmt.Sprintf("step %d (%s): %s", n, st.Call, d))
	}
	sess.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"failures": nonNil(diffs)})
}

// report lists everything that went wrong in a session: mismatched or
// unexpected requests, unused exchanges, wrong outcomes, and call steps the
// runner never reported.
func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r.PathValue("id"))
	if sess == nil {
		return
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	failures := append([]string{}, sess.failures...)
	for i, st := range sess.c.Steps {
		if st.Call != "" && !sess.reported[i] {
			failures = append(failures, fmt.Sprintf("step %d (%s): never reported", i, st.Call))
		}
	}
	for i, e := range sess.exchanges {
		if e.left > 0 && !e.ex.optional {
			failures = append(failures, fmt.Sprintf("exchange %d (%s): used %d of %d times", i, e.ex.describe(), e.ex.Times-e.left, e.ex.Times))
		}
	}
	s.record(sess.c.ID, r.PathValue("id"), failures)
	writeJSON(w, http.StatusOK, map[string]any{"failures": failures})
}

// RecordResults makes the server write one JSON line to w for every session
// report a runner reads: {"case", "session", "failures"}. A harness running
// several SDKs against one server collects their outcomes from it.
func (s *Server) RecordResults(w io.Writer) {
	s.results = w
}

func (s *Server) record(caseID, session string, failures []string) {
	if s.results == nil {
		return
	}
	b, _ := json.Marshal(map[string]any{"case": caseID, "session": session, "failures": nonNil(failures)})
	s.resultsMu.Lock()
	defer s.resultsMu.Unlock()
	_, _ = s.results.Write(append(b, '\n'))
}

func (e Exchange) describe() string {
	switch {
	case e.Token != nil:
		return pathToken
	case e.JWKS != nil:
		return pathJWKS
	}
	return e.Procedure
}

// serveSDK answers the SDK's own traffic from the session's exchanges.
func (s *Server) serveSDK(w http.ResponseWriter, r *http.Request) {
	sess := s.session(w, r.PathValue("id"))
	if sess == nil {
		return
	}
	rest := r.PathValue("rest")
	body, _ := io.ReadAll(r.Body)

	sess.mu.Lock()
	defer sess.mu.Unlock()
	fail := func(format string, args ...any) {
		sess.failures = append(sess.failures, fmt.Sprintf("request %s: ", rest)+fmt.Sprintf(format, args...))
	}

	var match func(Exchange) bool
	var problems []string
	switch rest {
	case pathToken:
		problems = s.checkToken(r, body)
		match = func(e Exchange) bool { return e.Token != nil }
	case pathJWKS:
		if r.Method != http.MethodGet {
			problems = append(problems, "method "+r.Method+", want GET")
		}
		match = func(e Exchange) bool { return e.JWKS != nil }
	default:
		problems = s.checkProcedure(r)
		match = func(e Exchange) bool { return e.Procedure == rest }
	}
	for _, p := range problems {
		fail("%s", p)
	}

	var st *exchangeState
	for _, e := range sess.exchanges {
		if e.left > 0 && match(e.ex) {
			st = e
			break
		}
	}
	if st == nil {
		fail("unexpected; no exchange left for it")
		writeJSON(w, http.StatusNotImplemented, map[string]any{"code": "unimplemented", "message": "conformance: unexpected request " + rest})
		return
	}
	st.left--
	for _, p := range s.matchRequest(st.ex, r, body) {
		fail("%s", p)
	}
	s.respond(w, st.ex)
}

// checkToken applies the rules every token request must follow.
func (s *Server) checkToken(r *http.Request, body []byte) []string {
	c := s.contract
	var problems []string
	if r.Method != http.MethodPost {
		problems = append(problems, "method "+r.Method+", want POST")
	}
	if !strings.HasPrefix(r.Header.Get(c.Headers.Authorization), "Basic ") {
		problems = append(problems, "no Basic client authentication")
	}
	if ct := r.Header.Get(c.Headers.ContentType); !strings.HasPrefix(ct, c.Token.Request.ContentType) {
		problems = append(problems, "content type "+strconv.Quote(ct))
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return append(problems, "form: "+err.Error())
	}
	if got := form.Get(c.Token.Request.GrantTypeParam); got != c.Token.GrantType {
		problems = append(problems, "grant type "+strconv.Quote(got))
	}
	return problems
}

// checkProcedure applies the rules every procedure call must follow.
func (s *Server) checkProcedure(r *http.Request) []string {
	c := s.contract
	var problems []string
	want := map[string]string{
		c.Headers.ConnectProtocolVersion: c.Transport.ConnectProtocolVersion,
	}
	if r.Method != http.MethodPost {
		problems = append(problems, "method "+r.Method+", want POST")
	}
	for h, v := range want {
		if got := r.Header.Get(h); got != v {
			problems = append(problems, fmt.Sprintf("%s %q, want %q", h, got, v))
		}
	}
	if ct := r.Header.Get(c.Headers.ContentType); !strings.HasPrefix(ct, c.Transport.ContentType) {
		problems = append(problems, "content type "+strconv.Quote(ct))
	}
	if !strings.HasPrefix(r.Header.Get(c.Headers.Authorization), c.Token.AuthScheme+" ") {
		problems = append(problems, "no bearer token")
	}
	if r.Header.Get("Cookie") != "" {
		problems = append(problems, "sent a cookie")
	}
	if ua := r.Header.Get(c.Headers.UserAgent); !strings.HasPrefix(ua, c.Transport.UserAgentPrefix) {
		problems = append(problems, "user agent "+strconv.Quote(ua))
	}
	return problems
}

// matchRequest checks a request against the exchange's own constraints.
func (s *Server) matchRequest(e Exchange, r *http.Request, body []byte) []string {
	m := e.Request
	switch {
	case e.Token != nil:
		m = e.Token
	case e.JWKS != nil:
		m = e.JWKS
	}
	if m == nil {
		return nil
	}
	var problems []string
	for h, v := range m.Headers {
		if got := r.Header.Get(h); got != v {
			problems = append(problems, fmt.Sprintf("header %s %q, want %q", h, got, v))
		}
	}
	if m.Form != nil {
		form, _ := url.ParseQuery(string(body))
		for k, v := range m.Form {
			if got := form.Get(k); got != v {
				problems = append(problems, fmt.Sprintf("form %s %q, want %q", k, got, v))
			}
		}
	}
	if m.JSON != nil {
		var got any
		if err := json.Unmarshal(body, &got); err != nil {
			return append(problems, "body is not JSON: "+err.Error())
		}
		if ok, err := ProtoEqual(m.JSON, got); err != nil || !ok {
			problems = append(problems, fmt.Sprintf("body %s, want %s", body, show(m.JSON)))
		}
	}
	return problems
}

// respond writes an exchange's response, filling in the default token and
// key set.
func (s *Server) respond(w http.ResponseWriter, e Exchange) {
	rs := e.Respond
	for h, v := range rs.Headers {
		w.Header().Set(h, v)
	}
	status := rs.Status
	if status == 0 {
		status = http.StatusOK
	}
	if rs.Body != "" {
		if w.Header().Get("Content-Type") == "" {
			w.Header().Set("Content-Type", "text/plain")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, rs.Body)
		return
	}
	body := rs.JSON
	switch {
	case body == nil && e.Token != nil:
		f := s.contract.Token.Response
		body = map[string]any{f.AccessToken: DefaultToken, "token_type": s.contract.Token.AuthScheme, f.ExpiresIn: defaultLifetime}
	case body == nil && e.JWKS != nil:
		body = s.keys.jwks(rs.Keys, s.contract)
	}
	writeJSON(w, status, body)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func nonNil[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}
