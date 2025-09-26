package tools

import (
	"strings"

	"github.com/cloudwego/eino/schema"
)

// Parameter builders for consistent tool schema creation

func str(desc string, req bool) *schema.ParameterInfo {
	return &schema.ParameterInfo{Type: schema.String, Desc: desc, Required: req}
}

func boolean(desc string, req bool) *schema.ParameterInfo {
	return &schema.ParameterInfo{Type: schema.Boolean, Desc: desc, Required: req}
}

func integer(desc string, req bool) *schema.ParameterInfo {
	return &schema.ParameterInfo{Type: schema.Integer, Desc: desc, Required: req}
}

func strArray(desc string, req bool) *schema.ParameterInfo {
	return &schema.ParameterInfo{Type: schema.Array, ElemInfo: str("", true), Desc: desc, Required: req}
}

func obj(desc string, req bool, subs map[string]*schema.ParameterInfo) *schema.ParameterInfo {
	return &schema.ParameterInfo{Type: schema.Object, SubParams: subs, Desc: desc, Required: req}
}

// makeToolInfo creates a ToolInfo with consistent structure
func makeToolInfo(name, desc string, params map[string]*schema.ParameterInfo, extra map[string]any) *schema.ToolInfo {
	return &schema.ToolInfo{
		Name:        strings.TrimSpace(name),
		Desc:        strings.TrimSpace(desc),
		Extra:       extra,
		ParamsOneOf: schema.NewParamsOneOfByParams(params),
	}
}
