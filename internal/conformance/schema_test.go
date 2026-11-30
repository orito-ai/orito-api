package conformance

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	schema "github.com/orito-ai/orito-api"
)

// TestExchangesMatchSchema decodes every procedure exchange's request and
// successful response with the RPC's own messages, so a case can't drift from
// the protos. The compat cases send unknown or malformed data on purpose and
// are skipped.
func TestExchangesMatchSchema(t *testing.T) {
	methods := schemaMethods(t)
	cases, err := LoadCases(schema.Cases())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if strings.HasPrefix(c.ID, "compat/") {
			continue
		}
		for i, e := range c.Exchanges {
			if e.Procedure == "" {
				continue
			}
			md, ok := methods[e.Procedure]
			if !ok {
				t.Errorf("%s: exchange %d: no procedure %s", c.ID, i, e.Procedure)
				continue
			}
			if e.Request != nil && e.Request.JSON != nil {
				checkJSON(t, c.ID, i, "request", e.Request.JSON, md.Input())
			}
			if e.Respond.JSON != nil && (e.Respond.Status == 0 || e.Respond.Status == 200) {
				checkJSON(t, c.ID, i, "response", e.Respond.JSON, md.Output())
			}
		}
	}
}

func checkJSON(t *testing.T, id string, i int, what string, v any, md protoreflect.MessageDescriptor) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Errorf("%s: exchange %d: %s: %v", id, i, what, err)
		return
	}
	if err := protojson.Unmarshal(b, dynamicpb.NewMessage(md)); err != nil {
		t.Errorf("%s: exchange %d: %s is not a %s: %v", id, i, what, md.FullName(), err)
	}
}

// schemaMethods compiles the protos and returns every RPC by its procedure
// path.
func schemaMethods(t *testing.T) map[string]protoreflect.MethodDescriptor {
	t.Helper()
	var names []string
	err := fs.WalkDir(schema.FS(), "proto", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".proto") {
			names = append(names, strings.TrimPrefix(p, "proto/"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	compiler := protocompile.Compiler{
		Resolver: protocompile.WithStandardImports(&protocompile.SourceResolver{
			Accessor: func(name string) (io.ReadCloser, error) {
				return schema.FS().Open(path.Join("proto", name))
			},
		}),
	}
	files, err := compiler.Compile(context.Background(), names...)
	if err != nil {
		t.Fatal(err)
	}
	methods := map[string]protoreflect.MethodDescriptor{}
	for _, f := range files {
		for i := 0; i < f.Services().Len(); i++ {
			sd := f.Services().Get(i)
			for j := 0; j < sd.Methods().Len(); j++ {
				md := sd.Methods().Get(j)
				methods[string(sd.FullName())+"/"+string(md.Name())] = md
			}
		}
	}
	return methods
}
