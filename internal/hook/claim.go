package hook

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"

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

	// Lumo Code sends these instead.
	LumoEvent string          `json:"event"`
	LumoTool  string          `json:"tool"`
	LumoArgs  json.RawMessage `json:"args"`
}

// fromLumo rewrites Lumo Code's input as Claude Code's. Lumo Code sends no id for the call, so a
// hash of its arguments keeps shell commands that run at the same time apart. Its file paths may
// be relative to the session's folder.
func (t *toolInput) fromLumo() error {
	switch t.LumoEvent {
	case "pre_tool":
		t.Event = "PreToolUse"
	case "post_tool":
		t.Event = "PostToolUse"
	default:
		return nil
	}
	if t.LumoTool == "bash__run" {
		t.ToolName = "Bash"
		sum := sha256.Sum256(t.LumoArgs)
		t.ToolUseID = hex.EncodeToString(sum[:8])
		return nil
	}
	t.ToolName = t.LumoTool
	var args struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(t.LumoArgs, &args); err != nil {
		return err
	}
	if args.Path != "" && !filepath.IsAbs(args.Path) {
		args.Path = filepath.Join(t.Cwd, args.Path)
	}
	t.ToolInput.FilePath = args.Path
	return nil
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
	if err := input.fromLumo(); err != nil {
		return err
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
