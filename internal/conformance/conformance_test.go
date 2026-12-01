package conformance

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/model"
)

func TestEmbeddedCasesLoad(t *testing.T) {
	cases, err := LoadCases(schema.Cases())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases {
		if c.Client.MaxAttempts < 1 {
			t.Errorf("%s: maxAttempts %d", c.ID, c.Client.MaxAttempts)
		}
	}
}

func TestParseCaseRejects(t *testing.T) {
	for name, src := range map[string]string{
		"unknown key":          "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{advanceClock: 1m}]\nbogus: 1\n",
		"unknown call":         "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: nope, expect: {result: {}}}]\n",
		"call without expect":  "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentity}]\n",
		"result and error":     "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentity, expect: {result: {}, error: {}}}]\n",
		"two endpoints":        "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{advanceClock: 1m}]\nexchanges: [{token: {}, procedure: p}]\n",
		"no clock":             "id: x\ndescription: d\nsteps: [{advanceClock: 1m}]\n",
		"profile":              "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nclient: {profile: other}\nsteps: [{advanceClock: 1m}]\n",
		"arg the call lacks":   "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getGroup, args: {kinds: [USER]}, expect: {result: {}}}]\n",
		"empty list":           "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentities, expect: {result: {identities: []}}}]\n",
		"empty map":            "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentity, args: {id: u}, expect: {result: {customAttributes: {}}}}]\n",
		"nested empty string":  "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentities, expect: {result: {identities: [{id: u, title: \"\"}]}}}]\n",
		"empty in an error":    "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentity, args: {id: u}, expect: {error: {class: NotFound, serverReasons: []}}}]\n",
		"args on a clock step": "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{advanceClock: 1m, args: {id: u}}]\n",
	} {
		if _, err := parseCase([]byte(src), false); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

// TestParseCaseNamesTheEmptyValue checks that the error points the case's
// author at the value to change.
func TestParseCaseNamesTheEmptyValue(t *testing.T) {
	src := "id: x\ndescription: d\nsteps: [{call: getIdentities, expect: {result: {identities: [{id: u, title: \"\"}]}}}]\n"
	for _, live := range []bool{false, true} {
		in := src
		if !live {
			in += "clock: 2026-10-06T12:00:00Z\n"
		}
		_, err := parseCase([]byte(in), live)
		if err == nil || !strings.Contains(err.Error(), "result $.identities[0].title") {
			t.Errorf("live %v: err = %v", live, err)
		}
	}
}

func TestParseCaseAccepts(t *testing.T) {
	for name, src := range map[string]string{
		"null asserts absence": "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentities, args: {kinds: [BOT]}, expect: {result: {identities: null}}}]\n",
		"any result":           "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentity, args: {id: u}, expect: {result: {}}}]\n",
		"any element":          "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentities, expect: {result: {identities: [{}, {}]}}}]\n",
		"not retried":          "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{call: getIdentity, args: {id: u}, expect: {result: {id: u}, sleeps: []}}]\n",
	} {
		if _, err := parseCase([]byte(src), false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCompare(t *testing.T) {
	actual := map[string]any{"id": "u1", "kind": "USER", "emails": []any{map[string]any{"value": "a", "primary": true}}, "title": nil}
	for _, c := range []struct {
		name     string
		expected any
		exact    bool
		ok       bool
	}{
		{"subset", map[string]any{"id": "u1"}, false, true},
		{"nested subset", map[string]any{"emails": []any{map[string]any{"value": "a"}}}, false, true},
		{"null asserts absence", map[string]any{"title": nil, "missing": nil}, false, true},
		{"wrong value", map[string]any{"kind": "BOT"}, false, false},
		{"missing key", map[string]any{"nope": "x"}, false, false},
		{"array length", map[string]any{"emails": []any{}}, false, false},
		{"exact catches extras", map[string]any{"id": "u1"}, true, false},
		{"exact whole", actual, true, true},
	} {
		if got := len(Compare(c.expected, actual, c.exact)) == 0; got != c.ok {
			t.Errorf("%s: ok = %v, want %v (%v)", c.name, got, c.ok, Compare(c.expected, actual, c.exact))
		}
	}
}

func TestProtoEqual(t *testing.T) {
	for _, c := range []struct {
		a, b any
		ok   bool
	}{
		{map[string]any{"page": 0, "id": "x"}, map[string]any{"id": "x"}, true},
		{map[string]any{"filter": map[string]any{}}, map[string]any{}, true},
		{map[string]any{"ids": []any{"a"}}, map[string]any{"ids": []any{"a", "b"}}, false},
		{map[string]any{"id": "x"}, map[string]any{"id": "y"}, false},
	} {
		if got, _ := ProtoEqual(c.a, c.b); got != c.ok {
			t.Errorf("ProtoEqual(%v, %v) = %v", c.a, c.b, got)
		}
	}
}

func contract(t *testing.T) *model.Contract {
	t.Helper()
	m, err := model.Load(schema.FS())
	if err != nil {
		t.Fatal(err)
	}
	return m.Contract
}

func TestSignResolvesClaims(t *testing.T) {
	c := contract(t)
	k, err := newKeys()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)
	tok, err := k.sign(signSpec{Claims: map[string]any{"sub": "u-1@t", "exp": "+5m"}}, now, Issuer, ClientID, c)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("token %q", tok)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	if claims["exp"] != float64(now.Add(5*time.Minute).Unix()) || claims["iss"] != Issuer || claims["aud"] != ClientID {
		t.Errorf("claims %v", claims)
	}
}

// harness plays a session by hand, the way an SDK would.
type harness struct {
	t   *testing.T
	srv *httptest.Server
	c   *model.Contract
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	cases, err := LoadCases(schema.Cases())
	if err != nil {
		t.Fatal(err)
	}
	c := contract(t)
	s, err := NewServer(cases, c)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return &harness{t: t, srv: srv, c: c}
}

func (h *harness) post(u string, body any, header map[string]string) map[string]any {
	h.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case string:
		r = strings.NewReader(b)
	default:
		bs, _ := json.Marshal(b)
		r = bytes.NewReader(bs)
	}
	req, _ := http.NewRequest(http.MethodPost, u, r)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	return h.do(req)
}

func (h *harness) do(req *http.Request) map[string]any {
	h.t.Helper()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return out
}

func (h *harness) report(id string) []any {
	h.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, h.srv.URL+"/_conformance/sessions/"+id+"/report", nil)
	return h.do(req)["failures"].([]any)
}

// sdkHeaders are the headers a well-behaved SDK sends with a procedure call.
func (h *harness) sdkHeaders(token string) map[string]string {
	return map[string]string{
		h.c.Headers.Authorization:          "Bearer " + token,
		h.c.Headers.ConnectProtocolVersion: h.c.Transport.ConnectProtocolVersion,
		h.c.Headers.ContentType:            h.c.Transport.ContentType,
		h.c.Headers.UserAgent:              h.c.Transport.UserAgentPrefix + "test/0",
	}
}

func (h *harness) mint(tokenURL string) string {
	h.t.Helper()
	form := url.Values{h.c.Token.Request.GrantTypeParam: {h.c.Token.GrantType}}.Encode()
	res := h.post(tokenURL, form, map[string]string{
		h.c.Headers.Authorization: "Basic Y2xpZW50LTE6c2VjcmV0LTE=",
		h.c.Headers.ContentType:   h.c.Token.Request.ContentType,
	})
	return res[h.c.Token.Response.AccessToken].(string)
}

const getIdentity = "orito.api.directory.v1.DirectoryService/GetIdentity"

func TestSessionPlaysACase(t *testing.T) {
	h := newHarness(t)
	sess := h.post(h.srv.URL+"/_conformance/sessions", map[string]any{"case": "identities/get-user-by-id"}, nil)
	id := sess["session"].(string)

	tok := h.mint(sess["tokenUrl"].(string))
	if tok != DefaultToken {
		t.Fatalf("token %q", tok)
	}
	ident := h.post(sess["baseUrl"].(string)+"/"+getIdentity, map[string]any{"id": "u-user-1@" + TenantID}, h.sdkHeaders(tok))
	if ident["identity"] == nil {
		t.Fatalf("response %v", ident)
	}
	result := map[string]any{
		"id": "u-user-1@" + TenantID, "kind": "USER", "username": "alice", "displayName": "Alice Example",
		"status": "STATUS_ACTIVE", "emails": []any{map[string]any{"address": "alice@example.test", "primary": true, "type": "work"}},
		"managerId": "u-user-0@" + TenantID, "language": "ja-JP", "region": "JP", "timeZone": "Asia/Tokyo",
		"created": "2026-01-02T03:04:05Z",
	}
	if f := h.post(h.srv.URL+"/_conformance/sessions/"+id+"/steps/0", map[string]any{"result": result}, nil)["failures"].([]any); len(f) != 0 {
		t.Errorf("step failures: %v", f)
	}
	if f := h.report(id); len(f) != 0 {
		t.Errorf("report: %v", f)
	}
}

func TestSessionReportsProblems(t *testing.T) {
	h := newHarness(t)
	sess := h.post(h.srv.URL+"/_conformance/sessions", map[string]any{"case": "identities/get-user-by-id"}, nil)
	id := sess["session"].(string)
	base := sess["baseUrl"].(string)

	tok := h.mint(sess["tokenUrl"].(string))
	// A wrong body, then a call no exchange covers.
	h.post(base+"/"+getIdentity, map[string]any{"id": "u-user-2@" + TenantID}, h.sdkHeaders(tok))
	h.post(base+"/"+getIdentity, map[string]any{"id": "u-user-1@" + TenantID}, h.sdkHeaders(tok))
	h.post(h.srv.URL+"/_conformance/sessions/"+id+"/steps/0", map[string]any{"result": map[string]any{"id": "user-2"}}, nil)

	got := h.report(id)
	joined := ""
	for _, f := range got {
		joined += f.(string) + "\n"
	}
	for _, want := range []string{"body", "unexpected", "step 0 (getIdentity): $.id"} {
		if !strings.Contains(joined, want) {
			t.Errorf("report lacks %q:\n%s", want, joined)
		}
	}
}

func TestReportCatchesUnusedExchangesAndUnreportedSteps(t *testing.T) {
	h := newHarness(t)
	sess := h.post(h.srv.URL+"/_conformance/sessions", map[string]any{"case": "identities/get-user-by-id"}, nil)
	got := h.report(sess["session"].(string))
	if len(got) != 2 {
		t.Errorf("want an unreported step and an unused exchange, got %v", got)
	}
}
