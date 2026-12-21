package codex

import (
	"context"
	"encoding/json"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
)

func (c *Codex) Models(ctx context.Context, dir string) agent.Catalog {
	path, err := c.LookPath("codex")
	if err != nil {
		return nil
	}
	return agent.Probe(ctx, dir, path, []string{"app-server"}, codexModels)
}

func codexModels(in *json.Encoder, out *json.Decoder) agent.Catalog {
	if in.Encode(json.RawMessage(`{"id":1,"method":"initialize","params":{"clientInfo":{"name":"hopback","version":"1"}}}`)) != nil {
		return nil
	}
	var models agent.Catalog
	for id := 1; ; id++ {
		type response struct {
			ID     int
			Error  json.RawMessage
			Result struct {
				NextCursor string
				Data       []struct {
					Model                     string
					IsDefault, Hidden         bool
					SupportedReasoningEfforts []struct{ ReasoningEffort string }
				}
			}
		}
		var msg response
		for msg.ID != id {
			msg = response{}
			if out.Decode(&msg) != nil {
				return nil
			}
		}
		if len(msg.Error) > 0 {
			return nil
		}
		if id == 1 {
			if in.Encode(json.RawMessage(`{"method":"initialized"}`)) != nil {
				return nil
			}
		} else {
			for _, m := range msg.Result.Data {
				if m.Hidden || m.Model == "" {
					continue
				}
				item := agent.Model{ID: m.Model, Default: m.IsDefault}
				for _, e := range m.SupportedReasoningEfforts {
					if e.ReasoningEffort != "" {
						item.Efforts = append(item.Efforts, e.ReasoningEffort)
					}
				}
				models = append(models, item)
			}
			if msg.Result.NextCursor == "" {
				return models
			}
		}
		params := map[string]string{}
		if msg.Result.NextCursor != "" {
			params["cursor"] = msg.Result.NextCursor
		}
		if in.Encode(map[string]any{"id": id + 1, "method": "model/list", "params": params}) != nil {
			return nil
		}
	}
}
