package authz

import (
	"context"
	"regexp"
	"strings"

	"github.com/midsbie/monke/internal/agent"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/tools"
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

// PolicyAuthorizer preempts prompts based on config/stores and delegates
// to base authorizer otherwise. It also records remembered user decisions.
type PolicyAuthorizer struct {
	cfg     *config.Config
	base    agent.Authorizer
	session Store
}

func NewPolicyAuthorizer(cfg *config.Config, base agent.Authorizer, store Store) *PolicyAuthorizer {
	return &PolicyAuthorizer{cfg: cfg, base: base, session: store}
}

func (p *PolicyAuthorizer) Authorize(ctx context.Context, call *tools.Call) (agent.AuthorizationResult, error) {
	if call.Provider().IsSafe() && p.cfg.Tools.Policy.AutoApproveSafe {
		return agent.AuthorizationResult{
			Status: agent.ToolAuthApproved,
			Source: agent.AuthSourcePolicy,
		}, nil
	}

	sub := Subject{Tool: call.Name(), Variant: ""}
	if v, ok := call.SubjectVariant(); ok {
		sub.Variant = strings.ToLower(strings.TrimSpace(v))
	}

	if pol, ok := p.getPolicy(call, sub); ok {
		return pol, nil
	}

	res, err := p.base.Authorize(ctx, call)
	if err != nil {
		return res, err
	}

	if res.Remember {
		p.session.Put(sub, Decision{Allow: res.IsApproved(), Remember: true})
	}

	return res, nil
}

// getPolicy checks for pre-defined policies and remembered decisions.
func (p *PolicyAuthorizer) getPolicy(call *tools.Call, sub Subject) (agent.AuthorizationResult, bool) {
	if sub.Variant != "" {
		if pol, ok := p.cfg.Tools.PolicyFor(call.Name()); ok {
			v := strings.ToLower(sub.Variant)
			if inStringSlice(v, pol.Deny.Subjects) || anyMatch(v, pol.Deny.SubjectPatterns) {
				return agent.AuthorizationResult{
					Status: agent.ToolAuthDeniedByUser,
					Source: agent.AuthSourcePolicy,
				}, true
			}
			if inStringSlice(v, pol.Allow.Subjects) || anyMatch(v, pol.Allow.SubjectPatterns) {
				return agent.AuthorizationResult{
					Status: agent.ToolAuthApproved,
					Source: agent.AuthSourcePolicy,
				}, true
			}
		}
	}

	if d, ok := p.session.Get(sub); ok {
		if d.Allow {
			return agent.AuthorizationResult{
				Status: agent.ToolAuthApproved,
				Source: agent.AuthSourceRemembered,
			}, true
		}
		return agent.AuthorizationResult{
			Status: agent.ToolAuthDeniedByUser,
			Source: agent.AuthSourceRemembered,
		}, true
	}

	return agent.AuthorizationResult{}, false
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
		} else if re, err := regexp.Compile(p); err != nil {
			continue
		} else if re.MatchString(s) {
			return true
		}
	}
	return false
}
