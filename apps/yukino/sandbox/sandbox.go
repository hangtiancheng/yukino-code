package sandbox

import (
	"context"
	"github.com/hangtiancheng/yukino-code/apps/yukino/utils"
)

type Sandbox interface {
	Implementation() string
	Prepare(context.Context, string, Config, string) (PreparedCommand, error)
	Available() bool
}

type PreparedCommand struct {
	Executable     string
	Args           []string
	Env            []string
	AnnotateOutput func(string) string
	Cleanup        func() error
}

type Config struct {
	ShellPath      string
	AllowWrite     []string
	DenyWrite      []string
	NetworkEnabled bool
}

func (c Config) shell() string {
	if c.ShellPath != "" {
		return c.ShellPath
	}
	return utils.DefaultShell()
}

func New() Sandbox { return newPlatformSandbox() }
