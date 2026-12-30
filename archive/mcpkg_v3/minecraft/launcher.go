package minecraft

import (
	"context"
	"errors"
	"io"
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

// LaunchWithLog captures one launch into an operation-scoped temporary log
// while still streaming output. The caller must delete the returned log path.
func LaunchWithLog(ctx context.Context, gameDir string, command []string, output io.Writer) (string, error) {
	if len(command) == 0 {
		return "", errors.New("launcher command is required after --")
	}
	file, err := os.CreateTemp("", ".mcpkg-launch-*.log")
	if err != nil {
		return "", err
	}
	path := file.Name()
	app := exec.CommandContext(ctx, command[0], command[1:]...)
	app.Dir = gameDir
	app.Stdin = os.Stdin
	app.Stdout = io.MultiWriter(output, file)
	app.Stderr = io.MultiWriter(output, file)
	runErr := app.Run()
	if closeErr := file.Close(); closeErr != nil && runErr == nil {
		runErr = closeErr
	}
	return path, runErr
}
