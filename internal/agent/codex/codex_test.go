package codex

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
)

func TestInteractiveCommands(t *testing.T) {
	c := New()
	c.LookPath = func(name string) (string, error) { return name, nil }
	if c.NewNativeID() != "" {
		t.Fatal("fabricated thread ID")
	}
	for _, id := range []string{"", "thread-1"} {
		cmd := c.Command(agent.LaunchSpec{NativeID: "ignored", ResumeNativeID: id, RoleInstructions: "role", OpeningPrompt: "open", ProjectDir: "repo", Env: []string{"HOPBACK_SESSION=s"}})
		want := []string{"codex"}
		if id != "" {
			want = append(want, "resume", id)
		}
		want = append(want, "--", "role\n\nopen")
		if !slices.Equal(cmd.Args, want) || cmd.Dir != "repo" || !slices.Contains(cmd.Env, "HOPBACK_SESSION=s") {
			t.Fatal(cmd.Args, cmd.Dir)
		}
	}
	c.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	if c.Available() == nil {
		t.Fatal("missing executable")
	}
}
func TestParkSkill(t *testing.T) {
	c, root := New(), t.TempDir()
	path := filepath.Join(root, ".agents", "skills", "park", "SKILL.md")
	if err := c.Install(root); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasPrefix(string(data), "---\nname: park") || !strings.Contains(string(data), "$park") {
		t.Fatal(err, string(data))
	}
	if err := os.WriteFile(path, []byte("personal"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := c.Install(root); !errors.Is(err, agent.ErrNotOwned) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "personal" {
		t.Fatal(err, string(data))
	}
}
