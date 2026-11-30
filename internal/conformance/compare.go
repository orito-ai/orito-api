package conformance

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

// plain converts v to plain JSON values (map[string]any, []any, float64,
// string, bool, nil), so values decoded from YAML and from JSON compare alike.
func plain(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	err = json.Unmarshal(b, &out)
	return out, err
}

// Compare reports how actual differs from expected, one line per difference.
//
// By default expected is a subset: a map lists only the keys it checks, and a
// null asserts the key is absent or null. Arrays must have the same length,
// and each element is compared the same way. With exact set, the two must be
// equal.
func Compare(expected, actual any, exact bool) []string {
	e, err := plain(expected)
	if err != nil {
		return []string{"expected: " + err.Error()}
	}
	a, err := plain(actual)
	if err != nil {
		return []string{"actual: " + err.Error()}
	}
	var diffs []string
	compare("$", e, a, exact, &diffs)
	return diffs
}

func compare(at string, e, a any, exact bool, diffs *[]string) {
	switch ev := e.(type) {
	case map[string]any:
		av, ok := a.(map[string]any)
		if !ok {
			*diffs = append(*diffs, fmt.Sprintf("%s: want an object, got %s", at, show(a)))
			return
		}
		for _, k := range sortedKeys(ev) {
			got, present := av[k]
			if ev[k] == nil {
				if present && got != nil {
					*diffs = append(*diffs, fmt.Sprintf("%s.%s: want absent or null, got %s", at, k, show(got)))
				}
				continue
			}
			if !present {
				*diffs = append(*diffs, fmt.Sprintf("%s.%s: missing, want %s", at, k, show(ev[k])))
				continue
			}
			compare(at+"."+k, ev[k], got, exact, diffs)
		}
		if exact {
			for _, k := range sortedKeys(av) {
				if _, listed := ev[k]; !listed && av[k] != nil {
					*diffs = append(*diffs, fmt.Sprintf("%s.%s: unexpected %s", at, k, show(av[k])))
				}
			}
		}
	case []any:
		av, ok := a.([]any)
		if !ok {
			*diffs = append(*diffs, fmt.Sprintf("%s: want an array, got %s", at, show(a)))
			return
		}
		if len(av) != len(ev) {
			*diffs = append(*diffs, fmt.Sprintf("%s: want %d elements, got %d: %s", at, len(ev), len(av), show(a)))
			return
		}
		for i := range ev {
			compare(fmt.Sprintf("%s[%d]", at, i), ev[i], av[i], exact, diffs)
		}
	default:
		if !reflect.DeepEqual(e, a) {
			*diffs = append(*diffs, fmt.Sprintf("%s: want %s, got %s", at, show(e), show(a)))
		}
	}
}

// ProtoEqual reports whether two request bodies are equal as proto-JSON,
// where an absent field and its zero value mean the same thing.
func ProtoEqual(expected, actual any) (bool, error) {
	e, err := plain(expected)
	if err != nil {
		return false, err
	}
	a, err := plain(actual)
	if err != nil {
		return false, err
	}
	return reflect.DeepEqual(dropZero(e), dropZero(a)), nil
}

// dropZero removes nulls, empty strings, zeros, false, and empty arrays and
// objects, recursively.
func dropZero(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range t {
			if x = dropZero(x); x != nil {
				out[k] = x
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		if len(t) == 0 {
			return nil
		}
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = dropZero(x)
		}
		return out
	case string:
		if t == "" {
			return nil
		}
	case float64:
		if t == 0 {
			return nil
		}
	case bool:
		if !t {
			return nil
		}
	}
	return v
}

func show(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
