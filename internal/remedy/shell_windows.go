package remedy

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

type powerShell struct{ path string }

func NewShell() (Shell, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	return powerShell{filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")}, nil
}

func (p powerShell) Run(ctx context.Context, script string) (string, error) {
	command := exec.CommandContext(ctx, p.path, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	command.Dir = filepath.Dir(p.path)
	var output, failure bytes.Buffer
	command.Stdout, command.Stderr = &output, &failure
	if err := command.Run(); err != nil {
		if message := clip(failure.String()); message != "" {
			return "", errors.New(message)
		}
		return "", err
	}
	return output.String(), nil
}
