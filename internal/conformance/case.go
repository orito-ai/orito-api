// Package conformance loads the conformance cases and serves them from the
// mock Orito server that every SDK's runner drives.
package conformance

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Case is one scenario: how to build the client, the calls to make with
// their expected outcomes, and the exchanges the server plays.
type Case struct {
	ID          string     `yaml:"id"`
	Description string     `yaml:"description"`
	Clock       time.Time  `yaml:"clock"`
	Client      Client     `yaml:"client"`
	Steps       []Step     `yaml:"steps"`
	Exchanges   []Exchange `yaml:"exchanges"`
}

// Client is what a case may set on the client it runs against.
type Client struct {
	// MaxAttempts defaults to 1, so a case only sees retries it asks for.
	MaxAttempts int      `yaml:"maxAttempts"`
	Scopes      []string `yaml:"scopes"`
	// Profile names the live server's settings the client uses (live cases
	// only); it defaults to DefaultProfile.
	Profile string `yaml:"profile"`
}

// Step is either a call or a clock advance.
type Step struct {
	Call         string         `yaml:"call"`
	Args         map[string]any `yaml:"args"`
	AdvanceClock Duration       `yaml:"advanceClock"`
	Expect       *Expect        `yaml:"expect"`
}

// Expect is the outcome of a call: a result or an error, and optionally the
// retry delays handed to the sleep hook.
type Expect struct {
	Result any            `yaml:"result"`
	Error  map[string]any `yaml:"error"`
	Sleeps []Duration     `yaml:"sleeps"`
	// Exact compares the whole result or error instead of the fields listed.
	Exact bool `yaml:"exact"`
}

// Exchange is one scripted request and its response. Exactly one of Token,
// JWKS and Procedure says which endpoint it answers.
type Exchange struct {
	Token     *Match  `yaml:"token"`
	JWKS      *Match  `yaml:"jwks"`
	Procedure string  `yaml:"procedure"`
	Request   *Match  `yaml:"request"`
	Respond   Respond `yaml:"respond"`
	// Times is how often the exchange is used; it defaults to 1.
	Times int `yaml:"times"`

	// optional exchanges are the defaults the mock adds; they need not be used.
	optional bool
}

// Match constrains a request. Unset fields match anything.
type Match struct {
	Headers map[string]string `yaml:"headers"`
	// Form is a subset of a token request's form fields.
	Form map[string]string `yaml:"form"`
	// JSON is a procedure's whole request body, compared as proto-JSON.
	JSON any `yaml:"json"`
}

// Respond is the response the mock sends.
type Respond struct {
	Status  int               `yaml:"status"`
	Headers map[string]string `yaml:"headers"`
	JSON    any               `yaml:"json"`
	// Body is sent as-is, for responses that aren't JSON.
	Body string `yaml:"body"`
	// Keys lists the signing keys a JWKS response publishes.
	Keys []string `yaml:"keys"`
}

// Duration is a Go duration string in YAML ("200ms", "47m").
type Duration time.Duration

// UnmarshalYAML parses a duration string.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*d = Duration(v)
	return nil
}

// Calls a case may make, and the args each takes, as conformance/README.md
// lists them. Each runner maps them to its SDK's API. The call names are also
// listed in conformance/case.schema.json; keep the two in step.
var calls = map[string][]string{
	"getIdentity":         {"id", "username", "attribute", "value"},
	"getIdentities":       identityListArgs,
	"listAllIdentities":   identityListArgs,
	"getGroup":            {"id", "code"},
	"getGroups":           groupListArgs,
	"listAllGroups":       groupListArgs,
	"verifyUserInfo":      {"meta"},
	"verifyUserInfoToken": {"token"},
}

var (
	identityListArgs = []string{"ids", "usernames", "kinds", "groupIds", "keywords", "page", "pageSize"}
	groupListArgs    = []string{"ids", "codes", "keywords", "parentId", "page", "pageSize"}
)

// casesDir is where cases live inside the cases file system.
const casesDir = "conformance/cases"

// LoadCases reads and validates every case under conformance/cases in fsys,
// sorted by ID. A case's ID must be its path without the extension.
func LoadCases(fsys fs.FS) ([]*Case, error) {
	var out []*Case
	err := fs.WalkDir(fsys, casesDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		c, err := parseCase(b, false)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if want := strings.TrimSuffix(strings.TrimPrefix(p, casesDir+"/"), path.Ext(p)); c.ID != want {
			return fmt.Errorf("%s: id %q, want %q", p, c.ID, want)
		}
		out = append(out, c)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, err
}

func parseCase(b []byte, live bool) (*Case, error) {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var c Case
	if err := dec.Decode(&c); err != nil {
		return nil, err
	}
	if err := c.validate(live); err != nil {
		return nil, err
	}
	if live && c.Client.Profile == "" {
		c.Client.Profile = DefaultProfile
	}
	if c.Client.MaxAttempts == 0 {
		c.Client.MaxAttempts = 1
	}
	for i := range c.Exchanges {
		if c.Exchanges[i].Times == 0 {
			c.Exchanges[i].Times = 1
		}
	}
	return &c, nil
}

// validate checks a case. A live case runs against a real server, so it has
// no exchanges, and its clock is the time its session starts.
func (c *Case) validate(live bool) error {
	switch {
	case c.ID == "" || c.Description == "" || len(c.Steps) == 0:
		return fmt.Errorf("id, description and steps are required")
	case !live && c.Clock.IsZero():
		return fmt.Errorf("clock is required")
	case live && !c.Clock.IsZero():
		return fmt.Errorf("a live case has no clock: its session starts at the current time")
	case live && len(c.Exchanges) > 0:
		return fmt.Errorf("a live case has no exchanges: the real server answers")
	case !live && c.Client.Profile != "":
		return fmt.Errorf("profile applies to live cases only")
	}
	for i, s := range c.Steps {
		switch {
		case s.Call != "" && s.AdvanceClock != 0:
			return fmt.Errorf("step %d: a step is a call or a clock advance, not both", i)
		case s.Call == "" && s.AdvanceClock <= 0:
			return fmt.Errorf("step %d: needs a call or a positive advanceClock", i)
		case s.Call == "" && len(s.Args) > 0:
			return fmt.Errorf("step %d: a clock advance takes no args", i)
		case s.Call != "" && calls[s.Call] == nil:
			return fmt.Errorf("step %d: unknown call %q", i, s.Call)
		case s.Call != "" && s.Expect == nil:
			return fmt.Errorf("step %d: a call needs an expect", i)
		case s.Expect != nil && (s.Expect.Result == nil) == (s.Expect.Error == nil):
			return fmt.Errorf("step %d: expect exactly one of result and error", i)
		}
		for _, k := range sortedKeys(s.Args) {
			if !slices.Contains(calls[s.Call], k) {
				return fmt.Errorf("step %d: %s takes no arg %q", i, s.Call, k)
			}
		}
		if s.Expect != nil {
			for _, e := range []struct {
				what string
				v    any
			}{{"result", s.Expect.Result}, {"error", s.Expect.Error}} {
				if at := emptyValue("$", e.v); at != "" {
					return fmt.Errorf("step %d: %s %s: canonical results leave out empty values, so this never matches; write null to assert absence", i, e.what, at)
				}
			}
		}
	}
	for i, e := range c.Exchanges {
		kinds := 0
		for _, set := range []bool{e.Token != nil, e.JWKS != nil, e.Procedure != ""} {
			if set {
				kinds++
			}
		}
		if kinds != 1 {
			return fmt.Errorf("exchange %d: set exactly one of token, jwks and procedure", i)
		}
		if e.Request != nil && e.Procedure == "" {
			return fmt.Errorf("exchange %d: request applies to procedures; token and jwks carry their own match", i)
		}
		if e.Times < 0 {
			return fmt.Errorf("exchange %d: negative times", i)
		}
	}
	return nil
}

// emptyValue returns the path of the first empty string, list or map held by
// a key of an expected result or error, or "" if there is none. Canonical
// results leave those out, so an expectation holding one can never match: a
// missing key fails Compare. An empty array element or an empty top-level
// value is allowed: there `{}` means "any element" or "any result".
func emptyValue(at string, v any) string {
	switch t := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(t) {
			if isEmpty(t[k]) {
				return at + "." + k
			}
			if p := emptyValue(at+"."+k, t[k]); p != "" {
				return p
			}
		}
	case []any:
		for i, x := range t {
			if p := emptyValue(fmt.Sprintf("%s[%d]", at, i), x); p != "" {
				return p
			}
		}
	}
	return ""
}

// isEmpty reports whether v is an empty string, list or map. Unlike dropZero,
// it keeps 0 and false, which canonical results report.
func isEmpty(v any) bool {
	switch t := v.(type) {
	case string:
		return t == ""
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}
