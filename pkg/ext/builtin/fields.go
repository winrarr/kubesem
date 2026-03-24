package builtin

func nestedStringValue(current map[string]any, path ...string) string {
	if len(path) == 0 {
		return ""
	}

	parent := current
	for _, part := range path[:len(path)-1] {
		if parent == nil {
			return ""
		}
		next, _ := parent[part].(map[string]any)
		parent = next
	}
	if parent == nil {
		return ""
	}
	value, _ := parent[path[len(path)-1]].(string)
	return value
}
