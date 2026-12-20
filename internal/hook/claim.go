package hook

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/sissythem/brain-kit/internal/compartment"
	"github.com/sissythem/brain-kit/internal/vault"
)

// toolInput is what Claude Code sends a PreToolUse or PostToolUse hook on stdin.
type toolInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Event     string `json:"hook_event_name"`
	ToolName  string `json:"tool_name"`
	ToolUseID string `json:"tool_use_id"`
	ToolInput struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"tool_input"`
}

// ClaimVaultWrites records which vault files a session changes, so its end hook commits those and
// no other session's. A file tool names its file, so after it runs the file is claimed. A shell
// command names none, so the vault's changed files are recorded before it runs and compared after.
// It prints nothing and never blocks a tool: outside a compartment, or for any other tool, it does
// nothing.
func ClaimVaultWrites(ctx context.Context, env Env, stdin io.Reader) error {
	var input toolInput
	if err := json.NewDecoder(stdin).Decode(&input); err != nil {
		return err
	}
	if input.SessionID == "" {
		return nil
	}
	if input.Cwd == "" {
		input.Cwd = env.WorkingDir
	}
	session, err := env.Finder.Session(input.Cwd)
	var guarded *compartment.GuardedError
	if errors.As(err, &guarded) || errors.Is(err, compartment.ErrNoCompartment) {
		return nil
	}
	if err != nil {
		return err
	}
	v := vault.New(session.Vault)
	if !v.Available() {
		return nil
	}
	switch {
	case input.ToolName == "Bash" && input.Event == "PreToolUse":
		return v.RecordBeforeShell(ctx, input.SessionID, input.ToolUseID)
	case input.ToolName == "Bash" && input.Event == "PostToolUse":
		return v.ClaimShellChanges(ctx, input.SessionID, input.ToolUseID)
	case input.Event == "PostToolUse":
		return v.Claim(ctx, input.SessionID, nonEmpty(input.ToolInput.FilePath, input.ToolInput.NotebookPath)...)
	}
	return nil
}

func nonEmpty(values ...string) []string {
	var kept []string
	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}
	return kept
}
