package authz

import (
	"github.com/midsbie/monke/internal/agent"
	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/workspace"
)

// Factory wraps an underlying AuthorizerFactory with a policy authorizer.
type Factory struct {
	base appagent.AuthorizerFactory
	cfg  *config.Config
	ws   *workspace.Workspace
}

func NewFactory(base appagent.AuthorizerFactory, cfg *config.Config, ws *workspace.Workspace) *Factory {
	return &Factory{base: base, cfg: cfg, ws: ws}
}

func (f *Factory) New(sessionID string) agent.Authorizer {
	base := f.base.New(sessionID)
	return NewPolicyAuthorizer(f.cfg, f.ws, base)
}
