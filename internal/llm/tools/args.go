package tools

// Parameter extraction utilities for tool arguments

// GetString extracts a string parameter with a default value
func GetString(args map[string]any, key string, defaultValue string) string {
	if val, exists := args[key]; exists {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return defaultValue
}

// GetBool extracts a boolean parameter with a default value
func GetBool(args map[string]any, key string, defaultValue bool) bool {
	if val, exists := args[key]; exists {
		if b, ok := val.(bool); ok {
			return b
		}
	}
	return defaultValue
}

// GetInt extracts an integer parameter with a default value
func GetInt(args map[string]any, key string, defaultValue int) int {
	if val, exists := args[key]; exists {
		if f, ok := val.(float64); ok {
			return int(f)
		}
		if i, ok := val.(int); ok {
			return i
		}
	}
	return defaultValue
}

// GetIntPtr extracts an integer parameter and returns a pointer, or nil if not present
func GetIntPtr(args map[string]any, key string) *int {
	if val, exists := args[key]; exists {
		if f, ok := val.(float64); ok {
			i := int(f)
			return &i
		}
		if i, ok := val.(int); ok {
			return &i
		}
	}
	return nil
}

// GetStringSlice extracts a string slice parameter with a default value
func GetStringSlice(args map[string]any, key string, defaultValue []string) []string {
	if val, exists := args[key]; exists {
		if slice, ok := val.([]any); ok {
			var result []string
			for _, item := range slice {
				if str, ok := item.(string); ok {
					result = append(result, str)
				}
			}
			return result
		}
	}
	return defaultValue
}

// GetArgvFromObject extracts argv from the nested object structure used by RUN_COMMAND
func GetArgvFromObject(args map[string]any, key string) ([]string, bool) {
	if argvRaw, exists := args[key]; exists {
		if argvMap, ok := argvRaw.(map[string]any); ok {
			if itemsRaw, itemsExists := argvMap["items"]; itemsExists {
				if itemsSlice, ok := itemsRaw.([]any); ok {
					var argv []string
					for _, item := range itemsSlice {
						if itemStr, ok := item.(string); ok {
							argv = append(argv, itemStr)
						}
					}
					return argv, true
				}
			}
		}
	}
	return nil, false
}

// GetStringMap extracts a map[string]string from a map[string]any parameter
func GetStringMap(args map[string]any, key string) map[string]string {
	result := make(map[string]string)
	if val, exists := args[key]; exists {
		if objMap, ok := val.(map[string]any); ok {
			for k, v := range objMap {
				if str, ok := v.(string); ok {
					result[k] = str
				}
			}
		}
	}
	return result
}