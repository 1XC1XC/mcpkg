package minecraft

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

// Launch runs an explicitly supplied launcher command; it does not guess an install.
func Launch(ctx context.Context, gameDir string, command []string) error {
	if len(command) == 0 {
		return errors.New("launcher command is required after --")
	}
	app := exec.CommandContext(ctx, command[0], command[1:]...)
	app.Dir = gameDir
	app.Stdin = os.Stdin
	app.Stdout = os.Stdout
	app.Stderr = os.Stderr
	return app.Run()
}
