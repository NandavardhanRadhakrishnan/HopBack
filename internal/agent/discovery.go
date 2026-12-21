package agent

import (
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"time"
)

type Model struct {
	ID      string
	Default bool
	Efforts []string
}

type Catalog []Model

func (c Catalog) Find(id string) (Model, bool) {
	for _, m := range c {
		if id == m.ID || (id == "" && m.Default) {
			return m, true
		}
	}
	return Model{}, false
}

type Discoverer interface {
	Models(ctx context.Context, dir string) Catalog
}

// Discover returns no choices on failure. Never substitute a previous catalog.
func Discover(ad Adapter, dir string) Catalog {
	d, ok := ad.(Discoverer)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return d.Models(ctx, dir)
}

// Probe runs only the adapter's metadata handshake. Both CLIs keep their
// stdio servers open after replying, so stop and reap them on every exit.
func Probe(ctx context.Context, dir, path string, args []string, exchange func(*json.Encoder, *json.Decoder) Catalog) Catalog {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	defer out.Close()
	if cmd.Start() != nil {
		return nil
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	return exchange(json.NewEncoder(in), json.NewDecoder(io.LimitReader(out, 8<<20)))
}
