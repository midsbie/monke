package llm

import (
	"github.com/cloudwego/eino/schema"
)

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

func NewCodingAgentTools() ([]*schema.ToolInfo, error) {
	mk := func(name, desc string, params map[string]*schema.ParameterInfo, extra map[string]any) *schema.ToolInfo {
		return &schema.ToolInfo{
			Name:        name,
			Desc:        desc,
			Extra:       extra,
			ParamsOneOf: schema.NewParamsOneOfByParams(params),
		}
	}

	tools := []*schema.ToolInfo{
		mk("LIST_DIR", "List entries in a directory.",
			map[string]*schema.ParameterInfo{
				"path":        str("Repo-relative path", true),
				"recursive":   boolean("Recurse into subdirs", false),
				"max_entries": integer("Limit results", false),
			},
			map[string]any{"idempotent": true, "readOnly": true},
		),

		mk("READ_FILE", "Read a file; prefer byte ranges for large files.",
			map[string]*schema.ParameterInfo{
				"path":       str("Repo-relative path", true),
				"byte_start": integer("Start offset", false),
				"byte_end":   integer("End offset (exclusive)", false),
			},
			map[string]any{"idempotent": true, "readOnly": true, "max_bytes": 200000},
		),

		mk("FIND_FILES", "Find files by glob/regex/type.",
			map[string]*schema.ParameterInfo{
				"root":        str("Search root", true),
				"name_glob":   str("Glob like **/*.go", false),
				"path_regex":  str("Path regex", false),
				"type":        str("file|dir|symlink", false),
				"max_results": integer("Limit", false),
			},
			map[string]any{"idempotent": true, "readOnly": true},
		),

		mk("GREP_REPO", "Search text across repo.",
			map[string]*schema.ParameterInfo{
				"root":           str("Search root", true),
				"pattern":        str("Needle (literal or regex)", true),
				"regex":          boolean("Interpret pattern as regex", false),
				"case_sensitive": boolean("Case sensitive match", false),
				"globs":          strArray("Limit to file globs", false),
				"max_matches":    integer("Limit", false),
			},
			map[string]any{"idempotent": true, "readOnly": true},
		),

		mk("EXPLAIN_CODE", "Explain a small code snippet or answer a focused question.",
			map[string]*schema.ParameterInfo{
				"language": str("Language hint", false),
				"code":     str("Snippet to explain", true),
				"question": str("Specific question", false),
			},
			map[string]any{"idempotent": true, "readOnly": true, "max_chars": 8000},
		),

		mk("RUN_COMMAND", "Run a whitelisted command in a sandbox.",
			map[string]*schema.ParameterInfo{
				"argv": obj("Command argv", true, map[string]*schema.ParameterInfo{
					"items": strArray("argv list", true),
				}), // if your schema supports direct arrays, replace this with array
				"workdir":     str("Working directory", false),
				"timeout_sec": integer("Kill after N seconds", false),
				"env":         obj("Whitelisted env", false, map[string]*schema.ParameterInfo{}),
			},
			map[string]any{"sideEffects": "process", "whitelist": []string{"go", "npm", "pnpm", "yarn", "pytest", "node", "deno", "make"}},
		),

		mk("REQUEST_USER_INPUT", "Ask targeted questions to unblock progress.",
			map[string]*schema.ParameterInfo{
				"questions": strArray("Questions to user", true),
				"why":       str("Brief rationale", false),
			},
			map[string]any{"yieldsToUser": true},
		),

		mk("EMIT_ASSUMPTIONS", "Declare assumptions and risks.",
			map[string]*schema.ParameterInfo{
				"items": &schema.ParameterInfo{
					Type: schema.Array, Required: true,
					ElemInfo: obj("Assumption item", true, map[string]*schema.ParameterInfo{
						"assumption": str("Assumption text", true),
						"risk":       str("Risk if false", true),
					}),
				},
			},
			map[string]any{"auditable": true},
		),

		mk("EMIT_TODO_LIST", "Sequenced plan with acceptance criteria.",
			map[string]*schema.ParameterInfo{
				"items": &schema.ParameterInfo{
					Type: schema.Array, Required: true,
					ElemInfo: obj("Todo item", true, map[string]*schema.ParameterInfo{
						"id":         str("Stable id", true),
						"title":      str("Short action", true),
						"rationale":  str("Why this matters", true),
						"acceptance": str("Definition of done", true),
						"files":      strArray("Files likely touched", false),
						"blockers":   strArray("Known blockers", false),
					}),
				},
				"depends_on": &schema.ParameterInfo{
					Type: schema.Array, Required: false,
					ElemInfo: &schema.ParameterInfo{
						Type: schema.Array, ElemInfo: str("Edge [from,to]", true),
					},
				},
			},
			map[string]any{"auditable": true, "requiresUserAck": true},
		),

		mk("APPLY_PATCH", "Apply unified diff; prefer dry_run first.",
			map[string]*schema.ParameterInfo{
				"patch":   str("Unified diff", true),
				"dry_run": boolean("Preview without writing", false),
				"intent":  str("Human-oriented purpose", false),
			},
			map[string]any{"sideEffects": "fs", "requires": "branch", "max_patch_bytes": 200000},
		),

		mk("WRITE_FILE", "Write or create a file.",
			map[string]*schema.ParameterInfo{
				"path":        str("Destination path", true),
				"content":     str("File content", true),
				"create_dirs": boolean("Create parent dirs", false),
			},
			map[string]any{"sideEffects": "fs", "requires": "branch"},
		),

		mk("SIGNAL_DONE", "Declare success and list artifacts.",
			map[string]*schema.ParameterInfo{
				"summary": str("What changed / why it works", true),
			},
			map[string]any{},
		),
	}

	return tools, nil
}
