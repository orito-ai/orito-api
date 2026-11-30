package typescript

import (
	"fmt"

	"github.com/orito-ai/orito-api/internal/model"
)

// baseType is a field's type, ignoring repetition and presence. int64 is a
// string when sent, as proto-JSON writes it, and a bigint when received, so a
// value past 2^53 keeps every digit.
func baseType(f model.Field, sent bool) (string, error) {
	switch f.Kind {
	case model.KindString, model.KindEnum, model.KindTimestamp:
		return "string", nil
	case model.KindBool:
		return "boolean", nil
	case model.KindInt32, model.KindDouble:
		return "number", nil
	case model.KindInt64:
		if sent {
			return "string", nil
		}
		return "bigint", nil
	case model.KindMessage:
		return f.Message, nil
	}
	return "", fmt.Errorf("field %s: kind %s is not supported", f.Name, f.Kind)
}

// field declares f in an interface. A sent message's fields are all
// optional, and may be undefined so a body can be built with conditionals
// (JSON.stringify drops them); a received one's are always present, as
// undefined when the field has presence and is absent.
func field(f model.Field, sent bool) (string, error) {
	t, err := baseType(f, sent)
	if err != nil {
		return "", err
	}
	if f.Repeated {
		t = "readonly " + t + "[]"
	}
	if sent {
		return fmt.Sprintf("readonly %s?: %s | undefined;", f.JSONName, t), nil
	}
	if f.HasPresence() {
		t += " | undefined"
	}
	return fmt.Sprintf("readonly %s: %s;", f.JSONName, t), nil
}

// decodeExpr is the expression that reads f from the object d.
func decodeExpr(f model.Field) (string, error) {
	key := fmt.Sprintf("d, %q", f.JSONName)
	switch {
	case f.Repeated && f.Kind == model.KindMessage:
		return fmt.Sprintf("decode.objects(%s).map(decode%s)", key, f.Message), nil
	case f.Repeated && (f.Kind == model.KindString || f.Kind == model.KindEnum || f.Kind == model.KindTimestamp):
		return fmt.Sprintf("decode.strings(%s)", key), nil
	case f.Repeated && f.Kind == model.KindBool:
		return fmt.Sprintf("decode.booleans(%s)", key), nil
	case f.Repeated && f.Kind == model.KindInt64:
		return fmt.Sprintf("decode.int64s(%s)", key), nil
	case f.Repeated:
		return "", fmt.Errorf("field %s: repeated %s is not supported", f.Name, f.Kind)
	case f.Kind == model.KindMessage:
		return fmt.Sprintf("decode.message(%s, decode%s)", key, f.Message), nil
	case f.Kind == model.KindInt64:
		// The getter already returns undefined for an absent value.
		if f.HasPresence() {
			return fmt.Sprintf("decode.int64(%s)", key), nil
		}
		return fmt.Sprintf("decode.int64(%s) ?? 0n", key), nil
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

// decoderSignature opens m's decoder, wrapping the parameter onto its own
// line the way Biome does when the line would be too long.
func decoderSignature(m model.Message) (string, error) {
	if m.Sent {
		return "", fmt.Errorf("message %s is both sent and received, which TypeScript does not support", m.Name)
	}
	param := "d"
	if len(m.Fields) == 0 {
		param = "_d" // an empty message reads nothing
	}
	line := fmt.Sprintf("export function decode%s(%s: decode.JSONObject): %s {", m.Name, param, m.Name)
	if len(line) <= lineWidth {
		return line, nil
	}
	return fmt.Sprintf("export function decode%s(\n  %s: decode.JSONObject,\n): %s {", m.Name, param, m.Name), nil
}
