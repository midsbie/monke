package authz

import (
	"context"
	"regexp"
	"strings"

	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/tools"
	"github.com/midsbie/monke/internal/workspace"
)

// Subject identifies a granular permission target within a tool.
// Example: tool RUN_COMMAND with variant "ls".
type Subject struct {
	Tool    string
	Variant string
}

// Decision encapsulates an allow/deny with optional remember flag.
type Decision struct {
	Allow    bool
	Remember bool
}

// Store is a simple key-value for remembered decisions.
type Store interface {
	Get(sub Subject) (Decision, bool)
	Put(sub Subject, d Decision)
}

// MemoryStore is an in-memory implementation (session-scoped).
type MemoryStore struct {
	m map[Subject]Decision
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{m: make(map[Subject]Decision)} }

func (s *MemoryStore) Get(sub Subject) (Decision, bool) { d, ok := s.m[sub]; return d, ok }
func (s *MemoryStore) Put(sub Subject, d Decision)      { s.m[sub] = d }

// Extractor computes a Subject for a tool call.
type Extractor interface {
	SubjectFor(call *tools.Call) Subject
}

// DefaultExtractor implements Extractor for built-in tools.
type DefaultExtractor struct{}

func (DefaultExtractor) SubjectFor(call *tools.Call) Subject {
	toolName := call.Name()
	if strings.EqualFold(toolName, "RUN_COMMAND") {
		cmd := call.Args().String("command", "")
		exe := firstExecutable(cmd)
		if exe == "" {
			exe = "unknown"
		}
		return Subject{Tool: "RUN_COMMAND", Variant: strings.ToLower(exe)}
	}
	// Fallback: just the tool name
	return Subject{Tool: toolName, Variant: "default"}
}

// firstExecutable extracts the first command token, skipping common wrappers
// like "env" and "sudo", and stopping at control operators.
func firstExecutable(script string) string {
	if script == "" {
		return ""
	}
	// Very small shlex that handles simple quotes; good enough for our allowlist.
	tokens := shlex(script)
	if len(tokens) == 0 {
		return ""
	}
	i := 0
	// Skip assignments (e.g., VAR=val cmd)
	for i < len(tokens) && strings.Contains(tokens[i], "=") && !strings.HasPrefix(tokens[i], "=") {
		i++
	}
	// Skip wrappers
	wrappers := map[string]struct{}{"env": {}, "sudo": {}}
	for i < len(tokens) {
		t := tokens[i]
		if _, ok := wrappers[strings.ToLower(t)]; ok {
			i++
			continue
		}
		if isControlOp(t) {
			return ""
		}
		return stripPath(t)
	}
	return ""
}

func isControlOp(t string) bool {
	switch t {
	case "|", ";", "&&", "||":
		return true
	default:
		return false
	}
}

func stripPath(s string) string {
	if s == "" {
		return s
	}
	// Keep basename only
	if idx := strings.LastIndexAny(s, "/\\"); idx >= 0 {
		return s[idx+1:]
	}
	return s
}

// PolicyAuthorizer preempts prompts based on config/stores and delegates
// to base authorizer otherwise. It also records remembered user decisions.
type PolicyAuthorizer struct {
	cfg       *config.Config
	ws        *workspace.Workspace
	base      agent.Authorizer
	extractor Extractor
	session   Store
	// Future: workspace store for persistence
}

func NewPolicyAuthorizer(cfg *config.Config, ws *workspace.Workspace, base agent.Authorizer) *PolicyAuthorizer {
	return &PolicyAuthorizer{
		cfg:       cfg,
		ws:        ws,
		base:      base,
		extractor: DefaultExtractor{},
		session:   NewMemoryStore(),
	}
}

func (p *PolicyAuthorizer) Authorize(ctx context.Context, call *tools.Call, preview string) (agent.AuthorizationResult, error) {
	// Global safe policy
	if call.Provider().IsSafe() && p.cfg != nil && p.cfg.Tools.Policy.AutoApproveSafe {
		return agent.AuthorizationResult{Status: agent.ToolAuthApproved, Reason: "auto-approved safe tool"}, nil
	}

	sub := p.extractor.SubjectFor(call)

	// Tool-specific: run_command allow/deny
	if strings.EqualFold(sub.Tool, "RUN_COMMAND") && p.cfg != nil {
		if rc := p.cfg.Tools.RunCommand; rc != nil {
			exe := strings.ToLower(sub.Variant)
			if inStringSlice(exe, rc.Deny.Commands) || anyMatch(preview, rc.Deny.Patterns) {
				return agent.AuthorizationResult{Status: agent.ToolAuthDeniedByUser, Reason: "denied by run_command policy"}, nil
			}
			if inStringSlice(exe, rc.Allow.Commands) || anyMatch(preview, rc.Allow.Patterns) {
				return agent.AuthorizationResult{Status: agent.ToolAuthApproved, Reason: "pre-approved by run_command policy"}, nil
			}
		}
	}

	// Remembered decisions (session)
	if d, ok := p.session.Get(sub); ok {
		if d.Allow {
			return agent.AuthorizationResult{Status: agent.ToolAuthApproved, Reason: "approved (remembered)"}, nil
		}
		return agent.AuthorizationResult{Status: agent.ToolAuthDeniedByUser, Reason: "denied (remembered)"}, nil
	}

	// Delegate to base authorizer (prompt path)
	res, err := p.base.Authorize(ctx, call, preview)
	if err != nil {
		return res, err
	}

	// Record remember decisions when applicable
	if res.Remember {
		p.session.Put(sub, Decision{Allow: res.IsApproved(), Remember: true})
		// Future: persist to workspace store based on cfg.Tools.Policy.RememberDecisions.Scope
	}

	return res, nil
}

func inStringSlice(s string, ss []string) bool {
	for _, v := range ss {
		if strings.EqualFold(s, v) {
			return true
		}
	}
	return false
}

func anyMatch(s string, pats []string) bool {
	for _, p := range pats {
		if p == "" {
			continue
		}
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// shlex is a tiny shell-like tokenizer supporting spaces, quotes, and simple escapes.
// It does not implement full POSIX shell parsing, but is sufficient to extract the
// first command token for allow/deny checks.
func shlex(s string) []string {
	var (
		tokens []string
		cur    []rune
		inS    bool // single quotes
		inD    bool // double quotes
		esc    bool
		rs     = []rune(s)
	)

	flush := func() {
		if len(cur) > 0 {
			tokens = append(tokens, string(cur))
			cur = cur[:0]
		}
	}

	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if esc {
			cur = append(cur, r)
			esc = false
			continue
		}
		switch r {
		case '\\':
			esc = true
		case '\'':
			if !inD {
				inS = !inS
			} else {
				cur = append(cur, r)
			}
		case '"':
			if !inS {
				inD = !inD
			} else {
				cur = append(cur, r)
			}
		case ' ', '\t', '\n':
			if inS || inD {
				cur = append(cur, r)
			} else {
				flush()
			}
		default:
			// Control operators as standalone tokens when outside quotes
			if !inS && !inD {
				// check two-char operators
				if r == '&' || r == '|' {
					if i+1 < len(rs) && rs[i+1] == r {
						flush()
						tokens = append(tokens, string([]rune{r, r}))
						i++
						continue
					}
				}
				if r == '|' || r == ';' {
					flush()
					tokens = append(tokens, string(r))
					continue
				}
			}
			cur = append(cur, r)
		}
	}
	flush()
	return tokens
}
