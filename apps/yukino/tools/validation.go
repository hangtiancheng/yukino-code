package tools

func invalidArguments(name string) ToolResult {
	return ToolResult{IsError: true, Output: "Invalid arguments for " + name}
}

func safeInteger(value any, fallback int) int {
	var n int64
	switch v := value.(type) {
	case int:
		n = int64(v)
	case int64:
		n = v
	case float64:
		n = int64(v)
		if float64(n) != v {
			return fallback
		}
	default:
		return fallback
	}
	if n > maxSafeInteger || n < -maxSafeInteger || int64(int(n)) != n {
		return fallback
	}
	return int(n)
}
