package claude

import (
	"context"
	"encoding/json"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/agent"
)

// Use the same initialize control response as the SDK's supportedModels.
func (c *Claude) Models(ctx context.Context, dir string) agent.Catalog {
	path, err := c.LookPath("claude")
	if err != nil {
		return nil
	}
	return agent.Probe(ctx, dir, path, []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence"}, claudeModels)
}

func claudeModels(in *json.Encoder, out *json.Decoder) agent.Catalog {
	if in.Encode(json.RawMessage(`{"type":"control_request","request_id":"1","request":{"subtype":"initialize"}}`)) != nil {
		return nil
	}
	for {
		var msg struct {
			Type     string
			Response struct {
				RequestID string `json:"request_id"`
				Response  struct {
					Models []struct {
						Value                 string
						SupportsEffort        bool
						SupportedEffortLevels []string
					}
				}
			}
		}
		if out.Decode(&msg) != nil {
			return nil
		}
		if msg.Type != "control_response" || msg.Response.RequestID != "1" {
			continue
		}
		var models agent.Catalog
		for _, m := range msg.Response.Response.Models {
			if m.Value == "" {
				continue
			}
			item := agent.Model{ID: m.Value, Default: m.Value == "default"}
			if m.SupportsEffort {
				item.Efforts = m.SupportedEffortLevels
			}
			models = append(models, item)
		}
		return models
	}
}
