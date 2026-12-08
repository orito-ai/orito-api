package model

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	schema "github.com/orito-ai/orito-api"
)

func TestLoadEmbedded(t *testing.T) {
	m, err := Load(schema.FS())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]Method{}
	for _, meth := range m.Methods() {
		byName[meth.Name] = meth
	}
	if got := byName["GetIdentity"].Procedure; got != "orito.api.directory.v1.DirectoryService/GetIdentity" {
		t.Errorf("GetIdentity procedure = %q", got)
	}
	if got := byName["BatchGetIdentities"].MaxBatch; got != 100 {
		t.Errorf("BatchGetIdentities max_batch = %d, want 100", got)
	}
	if got := m.Scopes(); len(got) != 1 || got[0] != "directory.read" {
		t.Errorf("scopes = %q", got)
	}
	// The server-mirror protos are still in the schema, but only the public
	// API is generated.
	for _, s := range m.Services {
		if !strings.HasPrefix(s.FullName, apiPackage) {
			t.Errorf("service %s generated", s.FullName)
		}
	}
}

// edited returns the embedded schema with text in one file replaced: each
// pair of oldNew is an old text and its replacement.
func edited(t *testing.T, path string, oldNew ...string) fs.FS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(schema.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(schema.FS(), p)
		if err != nil {
			return err
		}
		if p == path {
			s := string(b)
			for i := 0; i+1 < len(oldNew); i += 2 {
				if !strings.Contains(s, oldNew[i]) {
					t.Fatalf("%s does not contain %q", path, oldNew[i])
				}
				s = strings.Replace(s, oldNew[i], oldNew[i+1], 1)
			}
			b = []byte(s)
		}
		out[p] = &fstest.MapFile{Data: b}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestLoadRejects(t *testing.T) {
	const contract = "contract/contract.yaml"
	const service = "proto/orito/api/directory/v1/directory_service.proto"
	const identity = "proto/orito/api/directory/v1/identity.proto"
	for _, tc := range []struct {
		name, path, old, new, wantErr string
	}{
		{"unknown contract key", contract, "  max_attempts: 3", "  max_attempts: 3\n  max_atempts: 3", "max_atempts"},
		{"missing contract key", contract, "  max_attempts: 3\n", "", "retry.max_attempts"},
		{"retryable code not a wire code", contract, "retryable_codes: [unavailable,", "retryable_codes: [unavailabel,", "unavailabel"},
		{"mapping to an unknown SDK code", contract, "resource_exhausted: rate_limited", "resource_exhausted: rate_limit", "rate_limit"},
		{"bad HTTP status", contract, `"404": unimplemented`, `"4O4": unimplemented`, "4O4"},
		{"jitter not implemented", contract, "jitter: full", "jitter: equal", "jitter"},
		{"RPC without scope", service, `option (orito.sdk.v1.method).scope = "directory.read";`, "", "GetIdentity: missing"},
		{"proto syntax error", identity, "message BotDetails {}", "message BotDetails {", "identity.proto"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(edited(t, tc.path, tc.old, tc.new))
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("Load error = %v, want one mentioning %q", err, tc.wantErr)
			}
		})
	}
}

func TestMessages(t *testing.T) {
	m, err := Load(schema.FS())
	if err != nil {
		t.Fatal(err)
	}
	fieldsOf := func(name string) map[string]Field {
		t.Helper()
		msg := m.MessageByName(name)
		if msg == nil {
			t.Fatalf("no %s message", name)
		}
		fields := map[string]Field{}
		for _, f := range msg.Fields {
			name := f.Name
			f.Name = ""
			fields[name] = f
		}
		return fields
	}
	for msg, want := range map[string]map[string]Field{
		"Identity": {
			"display_name": {JSONName: "displayName", Kind: KindString},
			"kind":         {JSONName: "kind", Kind: KindEnum, Enum: "IdentityKind"},
			"created":      {JSONName: "created", Kind: KindTimestamp},
			"user":         {JSONName: "user", Kind: KindMessage, Message: "UserDetails", Oneof: "details"},
		},
		"UserDetails": {
			"emails":     {JSONName: "emails", Kind: KindMessage, Message: "Email", Repeated: true},
			"status":     {JSONName: "status", Kind: KindEnum, Enum: "UserDetailsStatus"},
			"last_login": {JSONName: "lastLogin", Kind: KindTimestamp, Optional: true},
			"manager_id": {JSONName: "managerId", Kind: KindString, Optional: true},
			"attributes": {JSONName: "attributes", Kind: KindMessage, Message: "AttributeValue", Repeated: true},
		},
		"IntegerValues":         {"values": {JSONName: "values", Kind: KindInt64, Repeated: true}},
		"ListIdentitiesRequest": {"kinds": {JSONName: "kinds", Kind: KindEnum, Enum: "IdentityKind", Repeated: true}},
	} {
		fields := fieldsOf(msg)
		for name, w := range want {
			if got := fields[name]; got != w {
				t.Errorf("%s.%s = %+v, want %+v", msg, name, got, w)
			}
		}
	}
	if m.MessageByName("LookupIdentityRequestUniqueAttribute") == nil {
		t.Error("nested messages are named by joining their path")
	}
	req := m.MessageByName("LookupIdentityRequest")
	if req == nil || len(req.Oneofs) != 1 || req.Oneofs[0].Name != "key" {
		t.Errorf("LookupIdentityRequest oneofs = %+v", req)
	}
	for _, s := range m.Services {
		for _, meth := range s.Methods {
			if m.MessageByName(meth.Input) == nil || m.MessageByName(meth.Output) == nil {
				t.Errorf("%s: input %q or output %q not collected", meth.Procedure, meth.Input, meth.Output)
			}
		}
	}
	for name, want := range map[string][2]bool{
		"ListIdentitiesRequest": {true, false},
		"PagingRequest":         {true, false},
		"Identity":              {false, true},
		"PagingResponse":        {false, true},
		"AttributeValue":        {false, true},
	} {
		msg := m.MessageByName(name)
		if msg == nil || msg.Sent != want[0] || msg.Received != want[1] {
			t.Errorf("%s: sent, received = %+v, want %v", name, msg, want)
		}
	}
}

func TestMessageNameCollision(t *testing.T) {
	// Two messages whose joined names are equal can't both be generated.
	fs := edited(t, "proto/orito/api/directory/v1/group.proto",
		"message Group {", "message GroupCode {}\n\nmessage Group {\n  message Code {}\n  Code code_msg = 200;\n  GroupCode other = 201;")
	if _, err := Load(fs); err == nil || !strings.Contains(err.Error(), "GroupCode") {
		t.Errorf("Load error = %v, want a GroupCode name collision", err)
	}
}
