package tools

import (
	"encoding/json"
	"fmt"
)

// Args wraps tool arguments and provides type-safe getter methods
type Args struct {
	data map[string]any
}

// NewArgs creates a new Args instance from a map
func NewArgs(data map[string]any) *Args { return &Args{data: data} }

// NewArgsFromJSON parses a JSON object string into Args.
func NewArgsFromJSON(argsJSON string) (*Args, error) {
	if argsJSON == "" {
		return NewArgs(make(map[string]any)), nil
	}

	var args map[string]any
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return nil, err
	}

	return NewArgs(args), nil
}

func (a *Args) Has(key string) bool {
	_, exists := a.data[key]
	return exists
}

// String extracts a string parameter with a default value
func (a *Args) String(key string, defaultValue string) string {
	if val, exists := a.data[key]; exists {
		if str, ok := val.(string); ok {
			return str
		}
	}
	return defaultValue
}

// RequiredString extracts a required string parameter, returns error if missing or wrong type
func (a *Args) RequiredString(key string) (string, error) {
	val := a.String(key, "")
	if val == "" {
		return "", fmt.Errorf("%s parameter is required", key)
	}
	return val, nil
}

// Bool extracts a boolean parameter with a default value
func (a *Args) Bool(key string, defaultValue bool) bool {
	if val, exists := a.data[key]; exists {
		if b, ok := val.(bool); ok {
			return b
		}
	}
	return defaultValue
}

// Int extracts an integer parameter with a default value
func (a *Args) Int(key string, defaultValue int) int {
	if val, exists := a.data[key]; exists {
		if f, ok := val.(float64); ok {
			return int(f)
		}
		if i, ok := val.(int); ok {
			return i
		}
	}
	return defaultValue
}

// IntPtr extracts an integer parameter and returns a pointer, or nil if not present
func (a *Args) IntPtr(key string) *int {
	if val, exists := a.data[key]; exists {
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

// StringSlice extracts a string slice parameter with a default value
func (a *Args) StringSlice(key string, defaultValue []string) []string {
	if val, exists := a.data[key]; exists {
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

// Argv extracts argv from a nested object structure.
// Returns a []string if the given key has a value in the form:
// { [key]: { items: []any } }
func (a *Args) Argv(key string) ([]string, bool) {
	if argvRaw, exists := a.data[key]; exists {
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

// StringMap extracts a map[string]string from a map[string]any parameter
func (a *Args) StringMap(key string) map[string]string {
	result := make(map[string]string)
	if val, exists := a.data[key]; exists {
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

// ObjectSlice extracts a slice of objects for complex structured data
func (a *Args) ObjectSlice(key string) []map[string]any {
	if val, exists := a.data[key]; exists {
		if slice, ok := val.([]any); ok {
			var result []map[string]any
			for _, item := range slice {
				if obj, ok := item.(map[string]any); ok {
					result = append(result, obj)
				}
			}
			return result
		}
	}
	return nil
}
