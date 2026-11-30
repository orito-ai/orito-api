package conformance

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// liveProfiles are a live server's settings; the hosts are placeholders.
var liveProfiles = map[string]Profile{
	DefaultProfile: {
		BaseURL: "https://api.example.test", TokenURL: "https://auth.example.test/token/t-1",
		JWKSURL: "https://api.example.test/jwks.json", Issuer: "https://portal.example.test/userinfo",
		ClientID: "live-client", ClientSecret: "live-secret", TenantID: "t-1",
	},
	"other": {
		BaseURL: "https://api.example.test", TokenURL: "https://auth.example.test/token/t-1",
		ClientID: "other-client", ClientSecret: "other-secret",
	},
}

const liveCase = `id: identities/alice
description: Alice, by the ID the fixtures hold.
steps:
  - call: getIdentity
    args: { id: "{{ .users.alice.id }}" }
    expect:
      result: { id: "{{ .users.alice.subject }}" }
  - advanceClock: 6m
  - call: verifyUserInfoToken
    args: { token: "{{ tamper .token }}" }
    expect:
      error: { class: UserInfoInvalid }
  - call: getIdentities
    args: { ids: {{ json .ids }} }
    expect:
      result: { identities: [{}, {}] }
`

var liveVars = map[string]any{
	"users": map[string]any{"alice": map[string]any{"id": "a-1", "subject": "u-a-1@t-1"}},
	"token": "h.p.c2lnbmF0dXJl",
	"ids":   []any{"a-1", "b-1"},
}

func TestLoadLiveCasesRendersTemplates(t *testing.T) {
	cases, err := LoadLiveCases(fstest.MapFS{"identities/alice.yaml": {Data: []byte(liveCase)}}, liveVars)
	if err != nil {
		t.Fatal(err)
	}
	c := cases[0]
	if got := c.Steps[0].Args["id"]; got != "a-1" {
		t.Errorf("id arg %v", got)
	}
	if got := c.Steps[2].Args["token"]; got == liveVars["token"] || !strings.HasPrefix(got.(string), "h.p.") {
		t.Errorf("tampered token %v", got)
	}
	if got := c.Steps[3].Args["ids"]; len(got.([]any)) != 2 {
		t.Errorf("json ids %v", got)
	}
	if c.Client.Profile != DefaultProfile {
		t.Errorf("profile %q", c.Client.Profile)
	}
}

func TestLoadLiveCasesRejects(t *testing.T) {
	for name, src := range map[string]string{
		"missing var": strings.Replace(liveCase, ".users.alice.id", ".users.bob.id", 1),
		"clock":       "id: x\ndescription: d\nclock: 2026-10-06T12:00:00Z\nsteps: [{advanceClock: 1m}]\n",
		"exchanges":   "id: x\ndescription: d\nsteps: [{advanceClock: 1m}]\nexchanges: [{token: {}}]\n",
		"wrong id":    "id: y\ndescription: d\nsteps: [{advanceClock: 1m}]\n",
	} {
		if _, err := LoadLiveCases(fstest.MapFS{"x.yaml": {Data: []byte(src)}}, liveVars); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestParseProfiles(t *testing.T) {
	if _, err := ParseProfiles([]byte(`{"profiles":{"default":{"baseUrl":"b","tokenUrl":"t","clientId":"c","clientSecret":"s"}}}`)); err != nil {
		t.Errorf("valid profiles: %v", err)
	}
	for name, src := range map[string]string{
		"no default":    `{"profiles":{"other":{"baseUrl":"b","tokenUrl":"t","clientId":"c","clientSecret":"s"}}}`,
		"no secret":     `{"profiles":{"default":{"baseUrl":"b","tokenUrl":"t","clientId":"c"}}}`,
		"unknown field": `{"profiles":{},"extra":1}`,
	} {
		if _, err := ParseProfiles([]byte(src)); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

func TestNewLiveServerRejectsUnknownProfile(t *testing.T) {
	c := &Case{ID: "x", Client: Client{Profile: "missing"}}
	if _, err := NewLiveServer([]*Case{c}, contract(t), liveProfiles); err == nil {
		t.Error("built a server for an unknown profile")
	}
}

// A live session hands out the profile's settings and a clock at the current
// time, signs tokens for the profile, and compares outcomes as a mock does.
func TestLiveSessionUsesProfile(t *testing.T) {
	src := `id: userinfo/signed
description: A token the mock signs, for the live profile.
client: { profile: other }
steps:
  - call: verifyUserInfoToken
    args: { token: { sign: { claims: { sub: u-1@t-1, exp: +5m } } } }
    expect:
      error: { class: UserInfoInvalid }
`
	cases, err := LoadLiveCases(fstest.MapFS{
		"userinfo/signed.yaml":  {Data: []byte(src)},
		"identities/alice.yaml": {Data: []byte(liveCase)},
	}, liveVars)
	if err != nil {
		t.Fatal(err)
	}
	c := contract(t)
	s, err := NewLiveServer(cases, c, liveProfiles)
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 11, 10, 9, 30, 0, 123456789, time.UTC)
	s.now = func() time.Time { return fixed }
	var results bytes.Buffer
	s.RecordResults(&results)
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	h := &harness{t: t, srv: srv, c: c}

	sess := h.post(srv.URL+"/_conformance/sessions", map[string]any{"case": "identities/alice"}, nil)
	for k, want := range map[string]string{
		"baseUrl": "https://api.example.test", "tokenUrl": "https://auth.example.test/token/t-1",
		"jwksUrl": "https://api.example.test/jwks.json", "issuer": "https://portal.example.test/userinfo",
		"clientId": "live-client", "clientSecret": "live-secret", "tenantId": "t-1",
	} {
		if got := sess[k]; got != want {
			t.Errorf("%s %v, want %s", k, got, want)
		}
	}
	if got := sess["case"].(map[string]any)["clock"]; got != "2026-11-10T09:30:00Z" {
		t.Errorf("clock %v", got)
	}
	id := sess["session"].(string)
	step := func(n string, body map[string]any) []any {
		return h.post(srv.URL+"/_conformance/sessions/"+id+"/steps/"+n, body, nil)["failures"].([]any)
	}
	if f := step("0", map[string]any{"result": map[string]any{"id": "u-a-1@t-1", "kind": "USER"}}); len(f) != 0 {
		t.Errorf("step 0: %v", f)
	}
	if f := step("2", map[string]any{"error": map[string]any{"class": "UserInfoExpired"}}); len(f) != 1 {
		t.Errorf("step 2 should differ in class: %v", f)
	}
	if f := step("3", map[string]any{"result": map[string]any{"identities": []any{map[string]any{"id": "u-a-1@t-1"}, map[string]any{"id": "u-b-1@t-1"}}}}); len(f) != 0 {
		t.Errorf("step 3: %v", f)
	}
	// No exchanges, so the report holds only the wrong outcome.
	if f := h.report(id); len(f) != 1 {
		t.Errorf("report: %v", f)
	}
	var line struct {
		Case     string   `json:"case"`
		Failures []string `json:"failures"`
	}
	if err := json.Unmarshal(results.Bytes(), &line); err != nil || line.Case != "identities/alice" || len(line.Failures) != 1 {
		t.Errorf("results line %q: %v", results.String(), err)
	}

	sess = h.post(srv.URL+"/_conformance/sessions", map[string]any{"case": "userinfo/signed"}, nil)
	if sess["clientId"] != "other-client" {
		t.Errorf("profile not used: %v", sess["clientId"])
	}
	token := sess["case"].(map[string]any)["steps"].([]any)[0].(map[string]any)["args"].(map[string]any)["token"].(string)
	if len(strings.Split(token, ".")) != 3 {
		t.Errorf("token not signed: %q", token)
	}
}
