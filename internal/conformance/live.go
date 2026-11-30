package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/orito-ai/orito-api/internal/model"
)

// DefaultProfile is the profile a live case uses unless it names another.
const DefaultProfile = "default"

// Profile is what a live session hands a runner to build its client: a real
// deployment's endpoints and a credential for it.
type Profile struct {
	BaseURL      string `json:"baseUrl"`
	TokenURL     string `json:"tokenUrl"`
	JWKSURL      string `json:"jwksUrl"`
	Issuer       string `json:"issuer"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	TenantID     string `json:"tenantId"`
}

// Profiles is the file `orito-mock -live` reads.
type Profiles struct {
	Profiles map[string]Profile `json:"profiles"`
}

// ParseProfiles reads a profiles file, and checks it has a default profile
// and that every profile names its endpoints and credential.
func ParseProfiles(b []byte) (map[string]Profile, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var ps Profiles
	if err := dec.Decode(&ps); err != nil {
		return nil, err
	}
	if _, ok := ps.Profiles[DefaultProfile]; !ok {
		return nil, fmt.Errorf("no %q profile", DefaultProfile)
	}
	for name, p := range ps.Profiles {
		if p.BaseURL == "" || p.TokenURL == "" || p.ClientID == "" || p.ClientSecret == "" {
			return nil, fmt.Errorf("profile %q: baseUrl, tokenUrl, clientId and clientSecret are required", name)
		}
	}
	return ps.Profiles, nil
}

// LoadLiveCases reads every case under fsys, sorted by ID, for a live server.
// Each file is first run as a text/template over vars, so a case can name
// what a deployment's fixtures hold ({{ .users.alice.id }}); a missing key is
// an error. A case's ID must be its path without the extension.
func LoadLiveCases(fsys fs.FS, vars any) ([]*Case, error) {
	var out []*Case
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		tpl, err := template.New(p).Option("missingkey=error").Funcs(liveFuncs).Parse(string(b))
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		var rendered bytes.Buffer
		if err := tpl.Execute(&rendered, vars); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		c, err := parseCase(rendered.Bytes(), true)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if want := strings.TrimSuffix(p, path.Ext(p)); c.ID != want {
			return fmt.Errorf("%s: id %q, want %q", p, c.ID, want)
		}
		out = append(out, c)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, err
}

// liveFuncs are the functions a live case's template may call.
var liveFuncs = template.FuncMap{
	"tamper": tamper,
	"json":   toJSON,
}

// toJSON writes a value as JSON, which is also YAML, so a case can expand a
// list or object from its variables: `items: {{ json .expected.users }}`.
func toJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// tamper changes one character in the middle of a compact JWS's signature,
// so a real token keeps its header and claims but no longer verifies. A
// middle character is used because the last may only carry padding bits.
func tamper(token string) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(parts[2]) < 2 {
		return "", fmt.Errorf("tamper: not a compact JWS")
	}
	sig := []byte(parts[2])
	i := len(sig) / 2
	if sig[i] == 'A' {
		sig[i] = 'B'
	} else {
		sig[i] = 'A'
	}
	parts[2] = string(sig)
	return strings.Join(parts, "."), nil
}

// NewLiveServer builds a server whose sessions point runners at a real
// deployment, with the settings of each case's profile, instead of playing
// exchanges. It only compares outcomes. Steps may still sign tokens with the
// mock's keys, which the deployment doesn't publish.
func NewLiveServer(cases []*Case, contract *model.Contract, profiles map[string]Profile) (*Server, error) {
	for _, c := range cases {
		if _, ok := profiles[c.Client.Profile]; !ok {
			return nil, fmt.Errorf("%s: unknown profile %q", c.ID, c.Client.Profile)
		}
	}
	s, err := NewServer(cases, contract)
	if err != nil {
		return nil, err
	}
	s.profiles = profiles
	s.now = time.Now
	return s, nil
}
