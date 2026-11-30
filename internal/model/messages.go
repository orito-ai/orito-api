package model

import (
	"fmt"
	"sort"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

const timestampFullName = "google.protobuf.Timestamp"

// Message is a wire message an SDK sends or receives.
type Message struct {
	// FullName is the proto name, e.g. orito.api.directory.v1.Identity.
	FullName string
	// Name is the message's path inside its package, joined without
	// separators: GetUsersRequest.Filter is "GetUsersRequestFilter". It is
	// unique across the schema, so every language can use it as is.
	Name   string
	Fields []Field
	Oneofs []Oneof
	// Sent and Received report whether the message is reachable from an
	// RPC's request or its response. A language may shape the two
	// differently: a request is built by the SDK, a response decoded.
	Sent, Received bool
}

// Oneof is a group of fields at most one of which is set.
type Oneof struct {
	Name   string   // proto name, e.g. user_key
	Fields []string // proto names of its members
}

// Kind is a field's type as the JSON mapping sees it.
type Kind string

const (
	KindString    Kind = "string"
	KindBool      Kind = "bool"
	KindInt32     Kind = "int32"
	KindInt64     Kind = "int64" // a JSON string in proto-JSON
	KindDouble    Kind = "double"
	KindEnum      Kind = "enum"      // the value's name, kept as a string
	KindTimestamp Kind = "timestamp" // an RFC 3339 string
	KindMessage   Kind = "message"
)

// Field is one field of a wire message.
type Field struct {
	Name     string // proto name, e.g. display_name
	JSONName string // proto-JSON name, e.g. displayName
	Kind     Kind
	// Message is the field's message type name (Message.Name) for KindMessage.
	Message string
	// Enum is the field's enum type name (Enum.Name) for KindEnum.
	Enum     string
	Repeated bool
	// Optional is set for proto3 `optional` fields, which have explicit presence.
	Optional bool
	// Oneof is the containing oneof's proto name, if any. Its members have
	// presence too.
	Oneof string
}

// HasPresence reports whether the field distinguishes "absent" from its zero
// value: messages, proto3 optional fields, and oneof members.
func (f Field) HasPresence() bool {
	return !f.Repeated && (f.Kind == KindMessage || f.Optional || f.Oneof != "")
}

// Enum is an enum a wire message uses. SDKs keep enum values as strings, so
// an unknown value survives; these are the values they know.
type Enum struct {
	FullName string
	Name     string // joined like Message.Name
	Values   []string
}

// collector walks every message reachable from the RPCs.
type collector struct {
	types    *protoregistry.Types
	messages map[string]*Message
	enums    map[string]*Enum
	names    map[string]string // short name -> full name, to catch collisions
}

func newCollector(types *protoregistry.Types) *collector {
	return &collector{types: types, messages: map[string]*Message{}, enums: map[string]*Enum{}, names: map[string]string{}}
}

// localName joins a descriptor's path inside its package: Outer.Inner is
// "OuterInner".
func localName(d protoreflect.Descriptor) string {
	pkg := string(d.ParentFile().Package())
	rest := strings.TrimPrefix(string(d.FullName()), pkg+".")
	return strings.ReplaceAll(rest, ".", "")
}

func (c *collector) claim(name, full string) error {
	if other, ok := c.names[name]; ok && other != full {
		return fmt.Errorf("schema: %s and %s would share the generated name %s", other, full, name)
	}
	c.names[name] = full
	return nil
}

func (c *collector) message(md protoreflect.MessageDescriptor) (string, error) {
	full := string(md.FullName())
	if m, ok := c.messages[full]; ok {
		return m.Name, nil
	}
	m := &Message{FullName: full, Name: localName(md)}
	if err := c.claim(m.Name, full); err != nil {
		return "", err
	}
	c.messages[full] = m

	oneofs := md.Oneofs()
	for i := 0; i < oneofs.Len(); i++ {
		od := oneofs.Get(i)
		if od.IsSynthetic() {
			continue
		}
		o := Oneof{Name: string(od.Name())}
		fs := od.Fields()
		for j := 0; j < fs.Len(); j++ {
			o.Fields = append(o.Fields, string(fs.Get(j).Name()))
		}
		m.Oneofs = append(m.Oneofs, o)
	}

	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		f := Field{
			Name:     string(fd.Name()),
			JSONName: fd.JSONName(),
			Repeated: fd.IsList(),
			Optional: fd.HasOptionalKeyword() && fd.ContainingOneof() != nil && fd.ContainingOneof().IsSynthetic(),
		}
		if od := fd.ContainingOneof(); od != nil && !od.IsSynthetic() {
			f.Oneof = string(od.Name())
		}
		if fd.IsMap() {
			return "", fmt.Errorf("%s.%s: map fields are not supported", full, fd.Name())
		}
		switch fd.Kind() {
		case protoreflect.StringKind:
			f.Kind = KindString
		case protoreflect.BoolKind:
			f.Kind = KindBool
		case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
			f.Kind = KindInt32
		case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
			f.Kind = KindInt64
		case protoreflect.DoubleKind:
			f.Kind = KindDouble
		case protoreflect.EnumKind:
			f.Kind = KindEnum
			name, err := c.enum(fd.Enum())
			if err != nil {
				return "", err
			}
			f.Enum = name
		case protoreflect.MessageKind:
			if string(fd.Message().FullName()) == timestampFullName {
				f.Kind = KindTimestamp
				break
			}
			f.Kind = KindMessage
			name, err := c.message(fd.Message())
			if err != nil {
				return "", err
			}
			f.Message = name
		default:
			return "", fmt.Errorf("%s.%s: field kind %s is not supported", full, fd.Name(), fd.Kind())
		}
		m.Fields = append(m.Fields, f)
	}
	return m.Name, nil
}

func (c *collector) enum(ed protoreflect.EnumDescriptor) (string, error) {
	full := string(ed.FullName())
	if e, ok := c.enums[full]; ok {
		return e.Name, nil
	}
	e := &Enum{FullName: full, Name: localName(ed)}
	if err := c.claim(e.Name, full); err != nil {
		return "", err
	}
	vs := ed.Values()
	seen := map[string]bool{}
	for i := 0; i < vs.Len(); i++ {
		if n := string(vs.Get(i).Name()); !seen[n] {
			seen[n] = true
			e.Values = append(e.Values, n)
		}
	}
	c.enums[full] = e
	return e.Name, nil
}

// sorted returns the collected messages and enums, each sorted by name.
func (c *collector) sorted() ([]Message, []Enum) {
	ms := make([]Message, 0, len(c.messages))
	for _, m := range c.messages {
		ms = append(ms, *m)
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
	es := make([]Enum, 0, len(c.enums))
	for _, e := range c.enums {
		es = append(es, *e)
	}
	sort.Slice(es, func(i, j int) bool { return es[i].Name < es[j].Name })
	return ms, es
}

// markDirections sets Sent and Received on every message reachable from a
// method's input or output.
func markDirections(ms []Message, methods []Method) {
	byName := make(map[string]*Message, len(ms))
	for i := range ms {
		byName[ms[i].Name] = &ms[i]
	}
	var walk func(name string, sent bool)
	walk = func(name string, sent bool) {
		m := byName[name]
		if (sent && m.Sent) || (!sent && m.Received) {
			return
		}
		if sent {
			m.Sent = true
		} else {
			m.Received = true
		}
		for _, f := range m.Fields {
			if f.Kind == KindMessage {
				walk(f.Message, sent)
			}
		}
	}
	for _, meth := range methods {
		walk(meth.Input, true)
		walk(meth.Output, false)
	}
}

// MessageByName returns the message named name, or nil.
func (m *Model) MessageByName(name string) *Message {
	for i := range m.Messages {
		if m.Messages[i].Name == name {
			return &m.Messages[i]
		}
	}
	return nil
}
