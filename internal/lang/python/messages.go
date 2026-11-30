package python

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/orito-ai/orito-api/internal/model"
)

// keywords are Python's reserved words, which can't name a dataclass field.
var keywords = map[string]bool{
	"False": true, "None": true, "True": true, "and": true, "as": true, "assert": true,
	"async": true, "await": true, "break": true, "class": true, "continue": true, "def": true,
	"del": true, "elif": true, "else": true, "except": true, "finally": true, "for": true,
	"from": true, "global": true, "if": true, "import": true, "in": true, "is": true,
	"lambda": true, "nonlocal": true, "not": true, "or": true, "pass": true, "raise": true,
	"return": true, "try": true, "while": true, "with": true, "yield": true,
}

// baseType is a field's Python type, ignoring repetition and presence. int64
// is a str when sent, as proto-JSON writes it, and an int when received.
func baseType(f model.Field, sent bool) (string, error) {
	switch f.Kind {
	case model.KindString, model.KindEnum, model.KindTimestamp:
		return "str", nil
	case model.KindBool:
		return "bool", nil
	case model.KindInt32:
		return "int", nil
	case model.KindDouble:
		return "float", nil
	case model.KindInt64:
		if sent {
			return "str", nil
		}
		return "int", nil
	case model.KindMessage:
		return f.Message, nil
	}
	return "", fmt.Errorf("field %s: kind %s is not supported", f.Name, f.Kind)
}

// sentField declares f as a TypedDict key: its proto-JSON name, so the dict
// is the request body as is. Lists are lists, which json.dumps writes.
func sentField(f model.Field) (string, error) {
	t, err := baseType(f, true)
	if err != nil {
		return "", err
	}
	if f.Repeated {
		t = "list[" + t + "]"
	}
	return fmt.Sprintf("%s: %s", f.JSONName, t), nil
}

// receivedField declares f as a dataclass field. Lists are tuples, so the
// dataclass stays immutable; a field with presence may be None.
func receivedField(f model.Field) (string, error) {
	if keywords[f.Name] {
		return "", fmt.Errorf("field %s: a Python keyword can't name a field", f.Name)
	}
	t, err := baseType(f, false)
	if err != nil {
		return "", err
	}
	switch {
	case f.Repeated:
		t = "tuple[" + t + ", ...]"
	case f.HasPresence():
		t += " | None"
	}
	return fmt.Sprintf("%s: %s", f.Name, t), nil
}

// decodeExpr is the expression that reads f from the mapping d.
func decodeExpr(f model.Field) (string, error) {
	key := fmt.Sprintf("d, %q", f.JSONName)
	switch {
	case f.Repeated && f.Kind == model.KindMessage:
		return fmt.Sprintf("decode.messages(%s, %s)", key, decoderName(f.Message)), nil
	case f.Repeated && (f.Kind == model.KindString || f.Kind == model.KindEnum || f.Kind == model.KindTimestamp):
		return fmt.Sprintf("decode.strings(%s)", key), nil
	case f.Repeated && f.Kind == model.KindBool:
		return fmt.Sprintf("decode.booleans(%s)", key), nil
	case f.Repeated && f.Kind == model.KindInt64:
		return fmt.Sprintf("decode.int64s(%s)", key), nil
	case f.Repeated:
		return "", fmt.Errorf("field %s: repeated %s is not supported", f.Name, f.Kind)
	case f.Kind == model.KindMessage:
		return fmt.Sprintf("decode.message(%s, %s)", key, decoderName(f.Message)), nil
	case f.Kind == model.KindInt64:
		// The getter already returns None for an absent value.
		if f.HasPresence() {
			return fmt.Sprintf("decode.int64(%s)", key), nil
		}
		return fmt.Sprintf("decode.int64(%s) or 0", key), nil
	}
	var get string
	switch {
	case f.Kind == model.KindString || f.Kind == model.KindEnum || f.Kind == model.KindTimestamp:
		get = "decode.string"
	case f.Kind == model.KindBool:
		get = "decode.boolean"
	case f.Kind == model.KindInt32:
		get = "decode.int32"
	default:
		return "", fmt.Errorf("field %s: decoding %s is not supported", f.Name, f.Kind)
	}
	if f.HasPresence() {
		return fmt.Sprintf("decode.optional(%s, %s)", key, get), nil
	}
	return fmt.Sprintf("%s(%s)", get, key), nil
}

// decodeArg is the keyword argument that sets f in its decoder's return
// statement, split over lines the way ruff does when it is too long.
func decodeArg(f model.Field) (string, error) {
	expr, err := decodeExpr(f)
	if err != nil {
		return "", err
	}
	const indent = 8 // inside `return X(`
	line := fmt.Sprintf("%s=%s,", f.Name, expr)
	if indent+len(line) <= lineWidth {
		return line, nil
	}
	// Only calls get this long: break inside the outermost parentheses.
	open := strings.Index(expr, "(")
	if open < 0 || !strings.HasSuffix(expr, ")") {
		return "", fmt.Errorf("field %s: %q is too long to format", f.Name, line)
	}
	args := expr[open+1 : len(expr)-1]
	if indent+4+len(args) > lineWidth {
		return "", fmt.Errorf("field %s: %q is too long to format", f.Name, line)
	}
	return fmt.Sprintf("%s=%s\n%s%s\n%s),", f.Name, expr[:open+1],
		strings.Repeat(" ", indent+4), args, strings.Repeat(" ", indent)), nil
}

// decoderName is the decoder function for a message: "decode_" + snake case.
func decoderName(message string) string { return "decode_" + snake(message) }

// decoderSignature opens m's decoder, wrapping the parameter onto its own
// line the way ruff does when the line would be too long.
func decoderSignature(m model.Message) (string, error) {
	if m.Sent {
		return "", fmt.Errorf("message %s is both sent and received, which Python does not support", m.Name)
	}
	param := "d"
	if len(m.Fields) == 0 {
		param = "_d" // an empty message reads nothing
	}
	line := fmt.Sprintf("def %s(%s: Mapping[str, Any]) -> %s:", decoderName(m.Name), param, m.Name)
	if len(line) <= lineWidth {
		return line, nil
	}
	return fmt.Sprintf("def %s(\n    %s: Mapping[str, Any],\n) -> %s:", decoderName(m.Name), param, m.Name), nil
}

// snake turns a message name into snake_case, keeping initialisms whole:
// "AICoworkerDetails" → "ai_coworker_details".
func snake(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if i > 0 && unicode.IsUpper(r) &&
			(unicode.IsLower(rs[i-1]) || (i+1 < len(rs) && unicode.IsLower(rs[i+1]))) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
