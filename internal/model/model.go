// Package model loads the schema (protos and contract) into one
// language-neutral model and validates it. Emitters only render the model;
// every decision is made here, so the four languages can't disagree.
package model

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/bufbuild/protocompile"
	"github.com/bufbuild/protocompile/linker"
	"go.yaml.in/yaml/v3"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"

	// Resolver finds cybozu/stability/options.proto and
	// cybozu/validate/options.proto in protoregistry.GlobalFiles, and only
	// these packages register them there. Keep both even while no proto
	// imports one: tests pass without them until a published proto uses it.
	_ "github.com/cybozu/protobuf/cybozu/stability"
	_ "github.com/cybozu/protobuf/cybozu/validate"
)

// Paths inside the schema file system.
const (
	protoDir     = "proto"
	contractPath = "contract/contract.yaml"
)

// apiPackage is the public API the SDKs call. The server-mirror protos still
// sit next to it until they are deleted (design/public-api.md, phase 5); their
// names overlap the public API's, so only the public API's services are
// generated.
const apiPackage = "orito.api."

// Names of the SDK custom options (proto/orito/sdk/v1/options.proto).
const (
	methodOption   protoreflect.FullName = "orito.sdk.v1.method"
	optionScope    protoreflect.Name     = "scope"
	optionMaxBatch protoreflect.Name     = "max_batch"
)

// Model is everything an emitter needs.
type Model struct {
	Services []Service
	// Messages and Enums are everything the RPCs send or receive, sorted by
	// name.
	Messages []Message
	Enums    []Enum
	Contract *Contract
}

// Service is one RPC service the SDKs call.
type Service struct {
	// FullName is the fully qualified name, e.g.
	// orito.api.directory.v1.DirectoryService.
	FullName string
	Methods  []Method
}

// Method is one RPC.
type Method struct {
	Service string // the service's full name
	Name    string // e.g. GetUser
	// Procedure is the Connect path: <service full name>/<method>.
	Procedure string
	Scope     string
	// MaxBatch is the most IDs one request may carry, or 0 for no limit.
	MaxBatch int
	// Input and Output are the request and response message names
	// (Message.Name).
	Input, Output string
}

// Methods returns every method of every service, in schema order.
func (m *Model) Methods() []Method {
	var out []Method
	for _, s := range m.Services {
		out = append(out, s.Methods...)
	}
	return out
}

// Scopes returns the distinct scopes the methods need, sorted.
func (m *Model) Scopes() []string {
	seen := map[string]bool{}
	var out []string
	for _, meth := range m.Methods() {
		if !seen[meth.Scope] {
			seen[meth.Scope] = true
			out = append(out, meth.Scope)
		}
	}
	sort.Strings(out)
	return out
}

// Load reads and validates the schema in fsys, which is rooted like this
// repository (proto/..., contract/contract.yaml).
func Load(fsys fs.FS) (*Model, error) {
	c, err := loadContract(fsys)
	if err != nil {
		return nil, err
	}
	services, messages, enums, err := loadServices(fsys)
	if err != nil {
		return nil, err
	}
	m := &Model{Services: services, Messages: messages, Enums: enums, Contract: c}
	if err := m.validate(); err != nil {
		return nil, err
	}
	return m, nil
}

func loadContract(fsys fs.FS) (*Contract, error) {
	b, err := fs.ReadFile(fsys, contractPath)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var c Contract
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", contractPath, err)
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Resolver finds the files the protos under proto/ import: their own files in
// fsys, the well-known types, and the options of buf.build/cybozu/protobuf,
// which the Go packages of github.com/cybozu/protobuf register.
func Resolver(fsys fs.FS) protocompile.Resolver {
	return protocompile.WithStandardImports(protocompile.CompositeResolver{
		&protocompile.SourceResolver{
			Accessor: func(name string) (io.ReadCloser, error) {
				return fsys.Open(path.Join(protoDir, name))
			},
		},
		protocompile.ResolverFunc(func(name string) (protocompile.SearchResult, error) {
			fd, err := protoregistry.GlobalFiles.FindFileByPath(name)
			if err != nil {
				return protocompile.SearchResult{}, err
			}
			return protocompile.SearchResult{Desc: fd}, nil
		}),
	})
}

func loadServices(fsys fs.FS) ([]Service, []Message, []Enum, error) {
	var names []string
	err := fs.WalkDir(fsys, protoDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".proto") {
			names = append(names, strings.TrimPrefix(p, protoDir+"/"))
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	sort.Strings(names)

	compiler := protocompile.Compiler{Resolver: Resolver(fsys)}
	files, err := compiler.Compile(context.Background(), names...)
	if err != nil {
		return nil, nil, nil, err
	}
	types, err := extensionTypes(files)
	if err != nil {
		return nil, nil, nil, err
	}
	col := newCollector(types)

	var services []Service
	for _, f := range files {
		svcs := f.Services()
		for i := 0; i < svcs.Len(); i++ {
			sd := svcs.Get(i)
			if !strings.HasPrefix(string(sd.FullName()), apiPackage) {
				continue
			}
			s := Service{FullName: string(sd.FullName())}
			ms := sd.Methods()
			for j := 0; j < ms.Len(); j++ {
				md := ms.Get(j)
				meth := Method{
					Service:   s.FullName,
					Name:      string(md.Name()),
					Procedure: s.FullName + "/" + string(md.Name()),
				}
				opt, err := customOption(md.Options(), methodOption, types)
				if err != nil {
					return nil, nil, nil, fmt.Errorf("%s: %w", meth.Procedure, err)
				}
				if meth.Input, err = col.message(md.Input()); err != nil {
					return nil, nil, nil, err
				}
				if meth.Output, err = col.message(md.Output()); err != nil {
					return nil, nil, nil, err
				}
				if opt != nil {
					meth.Scope = opt.Get(opt.Descriptor().Fields().ByName(optionScope)).String()
					meth.MaxBatch = int(opt.Get(opt.Descriptor().Fields().ByName(optionMaxBatch)).Int())
				}
				s.Methods = append(s.Methods, meth)
			}
			services = append(services, s)
		}
	}
	messages, enums := col.sorted()
	var methods []Method
	for _, s := range services {
		methods = append(methods, s.Methods...)
	}
	markDirections(messages, methods)
	return services, messages, enums, nil
}

// extensionTypes returns a resolver for every extension the schema defines,
// so custom options can be read without generated Go code for them.
func extensionTypes(files linker.Files) (*protoregistry.Types, error) {
	types := new(protoregistry.Types)
	for _, f := range files {
		exts := f.Extensions()
		for i := 0; i < exts.Len(); i++ {
			if err := types.RegisterExtension(dynamicpb.NewExtensionType(exts.Get(i))); err != nil {
				return nil, err
			}
		}
	}
	return types, nil
}

// customOption returns the value of the extension named name on opts, or
// nil if it isn't set. opts is re-parsed with types so the extension is
// decoded however the compiler stored it.
func customOption(opts proto.Message, name protoreflect.FullName, types *protoregistry.Types) (protoreflect.Message, error) {
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(opts)
	if err != nil {
		return nil, err
	}
	fresh := opts.ProtoReflect().New().Interface()
	if err := (proto.UnmarshalOptions{Resolver: types}).Unmarshal(b, fresh); err != nil {
		return nil, err
	}
	var found protoreflect.Message
	fresh.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.IsExtension() && fd.FullName() == name {
			found = v.Message()
			return false
		}
		return true
	})
	return found, nil
}

func (m *Model) validate() error {
	if len(m.Services) == 0 {
		return fmt.Errorf("schema: no services")
	}
	names := map[string]string{}
	for _, meth := range m.Methods() {
		if meth.Scope == "" {
			return fmt.Errorf("%s: missing (orito.sdk.v1.method).scope", meth.Procedure)
		}
		if meth.MaxBatch < 0 {
			return fmt.Errorf("%s: negative max_batch", meth.Procedure)
		}
		// Emitters name constants after the method alone, so two services
		// can't share a method name.
		if other, ok := names[meth.Name]; ok {
			return fmt.Errorf("%s: method name also used by %s", meth.Procedure, other)
		}
		names[meth.Name] = meth.Procedure
	}
	return nil
}
