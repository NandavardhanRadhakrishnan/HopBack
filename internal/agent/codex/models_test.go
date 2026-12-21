package codex

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
)

func TestCatalogAndLaunchFlags(t *testing.T) {
	var requests bytes.Buffer
	response := `{"id":1,"result":{}}
{"method":"notice"}
{"id":2,"result":{"nextCursor":"next","data":[{"model":"alpha","isDefault":true,"supportedReasoningEfforts":[{"reasoningEffort":"high"}]}]}}
{"id":3,"result":{"data":[{"model":"beta"},{"model":"hidden","hidden":true}]}}`
	c := codexModels(json.NewEncoder(&requests), json.NewDecoder(strings.NewReader(response)))
	m, ok := c.Find("")
	if !ok || len(c) != 2 || !slices.Equal(m.Efforts, []string{"high"}) || c[1].ID != "beta" || !strings.Contains(requests.String(), "next") {
		t.Fatal(c, requests.String())
	}
	a := New()
	spec := agent.LaunchSpec{Model: "alpha", Effort: "high", OpeningPrompt: "hello"}
	args := a.Command(spec).Args
	if !strings.Contains(strings.Join(args, " "), `--model alpha -c model_reasoning_effort="high"`) {
		t.Fatal(args)
	}
	spec.ResumeNativeID = "original"
	args = a.Command(spec).Args
	if slices.Contains(args, "--model") || slices.Contains(args, "-c") {
		t.Fatal(args)
	}
}

func TestInstalledDiscovery(t *testing.T) {
	if os.Getenv("HOPBACK_TEST_INSTALLED") != "1" {
		t.Skip("requires an installed CLI")
	}
	models := agent.Discover(New(), ".")
	m, ok := models.Find("")
	if !ok || len(m.Efforts) == 0 {
		t.Fatalf("expected a default model with effort metadata, got %v", models)
	}
	t.Logf("%d models, default %s, efforts %v", len(models), m.ID, m.Efforts)
}
