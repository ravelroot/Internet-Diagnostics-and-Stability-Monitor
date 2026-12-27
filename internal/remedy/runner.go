package remedy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const Timeout = 90 * time.Second

type Shell interface {
	Run(ctx context.Context, script string) (string, error)
}

type Runner struct {
	Shell    Shell
	Elevated bool
}

type Result struct {
	Remedy   Remedy
	UndoData string
}

func (r Runner) Apply(ctx context.Context, id string, c Context) (Result, error) {
	remedy, err := Find(id)
	if err != nil {
		return Result{}, err
	}
	result := Result{Remedy: remedy}
	if remedy.Admin && !r.Elevated {
		return result, ErrNeedsAdmin
	}
	script, err := remedy.apply(c)
	if err != nil {
		return result, err
	}
	output, err := r.run(ctx, script)
	if err != nil {
		return result, err
	}
	if remedy.Undoable {
		if result.UndoData = strings.TrimSpace(output); !json.Valid([]byte(result.UndoData)) {
			return result, fmt.Errorf("a correção foi aplicada, mas o estado anterior não pôde ser lido: %q", clip(output))
		}
	}
	return result, nil
}

func (r Runner) Undo(ctx context.Context, id string, c Context, data string) error {
	remedy, err := Find(id)
	if err != nil {
		return err
	}
	if !remedy.Undoable || data == "" || data == noUndo {
		return ErrNotUndoable
	}
	if remedy.Admin && !r.Elevated {
		return ErrNeedsAdmin
	}
	script, err := remedy.undo(c, data)
	if err != nil {
		return err
	}
	_, err = r.run(ctx, script)
	return err
}

func (r Runner) run(ctx context.Context, script string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	output, err := r.Shell.Run(ctx, prelude+"try { "+script+" } catch { [Console]::Error.Write($_.Exception.Message); exit 1 }")
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", errors.New("o Windows demorou demais para responder")
	}
	return output, err
}

func clip(text string) string {
	const limit = 300
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}
