// Package golang renders the model as Go source for orito-sdk-go.
package golang

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/orito-ai/orito-api/internal/model"
)

//go:embed templates/*.tmpl
var templates embed.FS

// outputs maps each template to the file it renders, relative to the SDK
// repository root.
var outputs = []struct{ template, path string }{
	{"procedures.go.tmpl", "internal/wire/procedures.gen.go"},
	{"contract.go.tmpl", "internal/contract/contract.gen.go"},
	{"messages.go.tmpl", "internal/wire/messages.gen.go"},
}

// Generate renders m. The result maps paths relative to the SDK repository
// root to gofmt-ed source.
func Generate(m *model.Model) (map[string][]byte, error) {
	t, err := template.New("").Funcs(funcs).ParseFS(templates, "templates/*.tmpl")
	if err != nil {
		return nil, err
	}
	out := make(map[string][]byte, len(outputs))
	for _, o := range outputs {
		var buf bytes.Buffer
		if err := t.ExecuteTemplate(&buf, o.template, m); err != nil {
			return nil, fmt.Errorf("%s: %w", o.template, err)
		}
		src, err := format.Source(buf.Bytes())
		if err != nil {
			return nil, fmt.Errorf("%s: gofmt: %w\n%s", o.path, err, buf.Bytes())
		}
		out[o.path] = src
	}
	return out, nil
}

var funcs = template.FuncMap{
	"q":        strconv.Quote,
	"camel":    camel,
	"lower":    strings.ToLower,
	"duration": duration,
	"float":    func(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) },
	"sorted":   model.Sorted,
	"byStatus": model.SortedStatus,
	"goField":  func(f model.Field) string { return camel(f.Name) },
	"goType":   goType,
}

// goType is a field's Go type in a wire struct.
func goType(f model.Field) (string, error) {
	var t string
	switch {
	case f.Kind == model.KindMessage:
		t = "*" + f.Message
	default:
		t = map[model.Kind]string{
			model.KindString: "string", model.KindBool: "bool", model.KindInt32: "int32",
			model.KindInt64: "Int64", model.KindDouble: "float64", model.KindEnum: "string",
			model.KindTimestamp: "string",
		}[f.Kind]
	}
	switch {
	case f.Repeated:
		return "[]" + t, nil
	case f.HasPresence() && f.Kind != model.KindMessage:
		return "*" + t, nil
	}
	return t, nil
}

// initialisms are spelled in capitals, per Go naming.
var initialisms = map[string]string{
	"ai": "AI", "api": "API", "http": "HTTP", "id": "ID", "ids": "IDs", "jwks": "JWKS",
	"jwt": "JWT", "mcp": "MCP", "oauth": "OAuth", "sdk": "SDK", "url": "URL",
}

// camel turns snake_case, kebab-case, colon:separated or dot.separated text
// into a Go identifier part: "not_found" → "NotFound", "directory.read" →
// "DirectoryRead".
func camel(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ':' || r == '.' }) {
		if up, ok := initialisms[strings.ToLower(w)]; ok {
			b.WriteString(up)
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

// duration writes ms as a Go time.Duration expression in the largest unit
// that represents it exactly.
func duration(ms model.Millis) string {
	d := ms.Duration()
	for _, u := range []struct {
		d    time.Duration
		name string
	}{{time.Hour, "Hour"}, {time.Minute, "Minute"}, {time.Second, "Second"}} {
		if d%u.d == 0 {
			if d == u.d {
				return "time." + u.name
			}
			return fmt.Sprintf("%d * time.%s", d/u.d, u.name)
		}
	}
	return fmt.Sprintf("%d * time.Millisecond", ms)
}
