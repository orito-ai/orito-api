package conformance

import (
	"encoding/json"
	"io/fs"
	"testing"

	schema "github.com/orito-ai/orito-api"
	"github.com/orito-ai/orito-api/internal/model"
)

// TestEmbeddedLiveCasesLoad renders every embedded live case with the example
// variables and builds a live server with the example profiles, so a case
// that names a missing variable, an unknown call or an unknown profile fails
// here rather than against a deployment.
func TestEmbeddedLiveCasesLoad(t *testing.T) {
	live, err := fs.Sub(schema.LiveCases(), "conformance/live")
	if err != nil {
		t.Fatal(err)
	}
	vb, err := fs.ReadFile(live, "vars.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var vars any
	if err := json.Unmarshal(vb, &vars); err != nil {
		t.Fatal(err)
	}
	cases, err := LoadLiveCases(live, vars)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no live cases")
	}
	pb, err := fs.ReadFile(live, "profiles.example.json")
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := ParseProfiles(pb)
	if err != nil {
		t.Fatal(err)
	}
	m, err := model.Load(schema.FS())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewLiveServer(cases, m.Contract, profiles); err != nil {
		t.Fatal(err)
	}
	reasons := m.Contract.Errors.ServerReasons
	for _, c := range cases {
		for i, s := range c.Steps {
			if s.Expect == nil || s.Expect.Error == nil {
				continue
			}
			got, _ := s.Expect.Error["serverReasons"].([]any)
			for _, r := range got {
				if _, ok := reasons[r.(string)]; !ok {
					t.Errorf("%s step %d: reason %v is not in errors.server_reasons", c.ID, i, r)
				}
			}
		}
	}
}
