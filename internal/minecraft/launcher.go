package minecraft

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// LauncherCommand runs in the registered game directory with caller-owned streams.
type LauncherCommand struct {
	Directory string
	Args      []string
	Input     io.Reader
	Output    io.Writer
	Errors    io.Writer
}

func (launcher LauncherCommand) Run(ctx context.Context) error {
	return launcher.run(ctx, launcher.Output, launcher.Errors)
}

// RunWithLog captures one launch into an operation-scoped temporary log.
// The caller removes the returned file.
func (launcher LauncherCommand) RunWithLog(ctx context.Context) (string, error) {
	file, err := os.CreateTemp("", ".mcpkg-launch-*.log")
	if err != nil {
		return "", err
	}
	runErr := launcher.run(ctx, io.MultiWriter(launcher.Output, file), io.MultiWriter(launcher.Errors, file))
	return file.Name(), errors.Join(runErr, file.Close())
}

func (launcher LauncherCommand) run(ctx context.Context, stdout, stderr io.Writer) error {
	if len(launcher.Args) == 0 {
		return errors.New("launcher command is required after --")
	}
	app := exec.CommandContext(ctx, launcher.Args[0], launcher.Args[1:]...)
	app.Dir = launcher.Directory
	app.Stdin, app.Stdout, app.Stderr = launcher.Input, stdout, stderr
	if err := app.Run(); err != nil {
		return fmt.Errorf("launcher %q: %w", launcher.Args[0], err)
	}
	return nil
}
