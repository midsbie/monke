package commands

import "context"

func Quit(_ context.Context, _ []string, d Deps) error {
	d.OnQuit()
	return nil
}
