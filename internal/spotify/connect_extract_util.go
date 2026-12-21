package spotify

import "strings"

func getMap(value any, path ...string) (map[string]any, bool) {
	for _, key := range path {
		m, _ := value.(map[string]any)
		value = m[key]
	}
	m, ok := value.(map[string]any)
	return m, ok
}

func getString(m map[string]any, key string) string {
	value, _ := m[key].(string)
	return value
}

func getInt(m map[string]any, key string) int {
	switch value := m[key].(type) {
	case int:
		return value
	case float64:
		return int(value)
	}
	return 0
}

func getNestedInt(m map[string]any, parent, key string) int {
	nested, _ := getMap(m, parent)
	return getInt(nested, key)
}

func getBool(m map[string]any, key string) bool {
	value, _ := m[key].(bool)
	return value
}

func getNestedBool(m map[string]any, parent, key string) bool {
	nested, _ := getMap(m, parent)
	return getBool(nested, key)
}

func dedupeStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
