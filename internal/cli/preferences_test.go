package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/model"
)

type catalogAgent struct {
	secondAgent
	catalog agent.Catalog
}

func (a *catalogAgent) Models(context.Context, string) agent.Catalog { return a.catalog }

func TestLaunchPreferences(t *testing.T) {
	a, first, _ := newApp(t, nil)
	ad := &catalogAgent{catalog: agent.Catalog{{ID: "fast", Default: true, Efforts: []string{"low"}}, {ID: "deep", Efforts: []string{"high"}}}}
	a.Others = []agent.Adapter{ad}
	src := newTUISource(a)
	pc, err := a.openHuman("")
	if err != nil {
		t.Fatal(err)
	}
	id := pc.Store.Project.ID
	legacy, err := a.preferencePath(id)
	if err != nil {
		t.Fatal(err)
	}
	legacy = strings.TrimSuffix(legacy, ".json") + ".txt"
	if err := os.MkdirAll(filepath.Dir(legacy), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("second\n"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := a.preferences(id)
	if err != nil || p.Harness != "second" {
		t.Fatal(p, err)
	}
	p.Defaults["second"] = agent.Settings{Model: "fast", Effort: "low"}
	p.Tasks["T-1"] = agent.Settings{Harness: "second", Model: "deep", Effort: "high"}
	if err := src.SavePreferences(id, "", p); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := run(a, "", "concierge"); code != 0 || len(ad.Specs) != 1 || ad.Specs[0].Model != "fast" || ad.Specs[0].Effort != "low" {
		t.Fatal(stderr, ad.Specs)
	}
	p, err = a.preferences(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Harness = first.Name()
	if err := src.SavePreferences(id, "", p); err != nil {
		t.Fatal(err)
	}
	task := &model.Task{ID: "T-1", Title: "work"}
	if _, err := a.fresh(pc, task, false); err != nil {
		t.Fatal(err)
	}
	if len(ad.Specs) != 2 || ad.Specs[1].Model != "deep" || ad.Specs[1].Effort != "high" {
		t.Fatal(ad.Specs)
	}
	if _, stderr, code := run(a, "", "resume"); code != 0 || len(ad.Specs) != 3 || ad.Specs[2].ResumeNativeID == "" || ad.Specs[2].Model != "" || ad.Specs[2].Effort != "" {
		t.Fatal(stderr, ad.Specs)
	}
	ad.catalog = nil
	if _, err := a.fresh(pc, task, false); err != nil {
		t.Fatal(err)
	}
	if len(ad.Specs) != 4 || ad.Specs[3].Model != "" || ad.Specs[3].Effort != "" {
		t.Fatal(ad.Specs)
	}
}
