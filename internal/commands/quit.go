package commands

import "context"

func Quit(_ context.Context, _ []string, d Deps) error {
	if d.OnQuit != nil {
		d.OnQuit()
	}
	return nil
}
