// Package codex integrates the interactive Codex CLI.
package codex

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/protocol"
)

type Codex struct{ LookPath func(string) (string, error) }

func New() *Codex                  { return &Codex{LookPath: exec.LookPath} }
func (*Codex) Name() string        { return "codex" }
func (*Codex) DisplayName() string { return "Codex" }
func (*Codex) NewNativeID() string { return "" }

func (c *Codex) Available() error {
	if _, err := c.LookPath("codex"); err != nil {
		return fmt.Errorf("Codex CLI not found on PATH: %w", err)
	}
	return nil
}

func (c *Codex) Command(spec agent.LaunchSpec) *exec.Cmd {
	path, err := c.LookPath("codex")
	if err != nil {
		path = "codex"
	}
	var args []string
	if spec.ResumeNativeID != "" {
		args = append(args, "resume", spec.ResumeNativeID)
	} else {
		if spec.Model != "" {
			args = append(args, "--model", spec.Model)
		}
		if spec.Effort != "" {
			args = append(args, "-c", fmt.Sprintf("model_reasoning_effort=%q", spec.Effort))
		}
	}
	if prompt := strings.TrimSpace(spec.RoleInstructions + "\n\n" + spec.OpeningPrompt); prompt != "" {
		args = append(args, "--", prompt)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = spec.ProjectDir
	cmd.Env = append(os.Environ(), spec.Env...)
	return cmd
}

// Codex exposes its thread ID to commands executed inside the conversation.
func (*Codex) DetectSession(env func(string) string) (string, bool) {
	id := env("CODEX_THREAD_ID")
	return id, id != ""
}

func (*Codex) Install(root string) error {
	skill := append([]byte(nil), protocol.ParkSkill()...)
	skill = append(skill, "\nIn Codex, invoke this skill with $park. Run hopback session current first to verify the active build session. Keep the existing HOPBACK_SESSION and CODEX_THREAD_ID environment variables intact.\n"...)
	return agent.InstallParkSkill(filepath.Join(root, ".agents", "skills", "park", "SKILL.md"), skill)
}
