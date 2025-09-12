package maputil

// Helper function to safely extract string from map
func StringOrEmpty(m map[string]any, key string) string {
	if val, exists := m[key]; exists {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return ""
}
