package authz

import (
	"github.com/midsbie/monke/internal/agent"
	appagent "github.com/midsbie/monke/internal/app/agent"
	"github.com/midsbie/monke/internal/config"
	"github.com/midsbie/monke/internal/workspace"
)

// Factory wraps an underlying AuthorizerFactory with a policy authorizer.
type Factory struct {
	base  appagent.AuthorizerFactory
	cfg   *config.Config
	ws    *workspace.Workspace
	store Store
}

func NewFactory(base appagent.AuthorizerFactory, cfg *config.Config, ws *workspace.Workspace) *Factory {
	return NewFactoryWithStore(base, cfg, ws, NewMemoryStore())
}

func NewFactoryWithStore(base appagent.AuthorizerFactory, cfg *config.Config, ws *workspace.Workspace, store Store) *Factory {
	return &Factory{base: base, cfg: cfg, ws: ws, store: store}
}

func (f *Factory) New(sessionID string) agent.Authorizer {
	base := f.base.New(sessionID)
	return NewPolicyAuthorizer(f.cfg, base, f.store)
}
