package bootstrap

import (
	"github.com/hangtiancheng/yukino-code/apps/yukino/prompt"
	"github.com/hangtiancheng/yukino-code/apps/yukino/tools"
)

type Invocation struct {
	ExplicitProvider    bool
	Name                string
	Policy              tools.ToolPolicy
	Replacement, Append *string
}

func (o Invocation) SystemPrompt(env prompt.EnvironmentContext) string {
	var text string
	if o.Replacement != nil {
		text = *o.Replacement
	} else {
		text = prompt.BuildSystemPrompt(env)
	}
	if o.Append != nil {
		text += "\n\n" + *o.Append
	}
	return text
}
