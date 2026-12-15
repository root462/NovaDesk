package cursor

import (
	"strings"

	"github.com/root462/NovaDesk/internal/cursorproto"
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"google.golang.org/protobuf/proto"
)

const cliLocalModelAPIKey = "novadesk-cursor-local"

func parameterDefs(contexts []contextOption) []cursorproto.Parameter {
	ctxValues := make([]cursorproto.EnumValue, 0, len(contexts))
	for _, c := range contexts {
		ctxValues = append(ctxValues, cursorproto.EnumValue{Value: c.Value, DisplayName: c.DisplayName})
	}
	effortValues := make([]cursorproto.EnumValue, 0, len(efforts))
	for _, e := range efforts {
		effortValues = append(effortValues, cursorproto.EnumValue{Value: e.Value, DisplayName: e.DisplayName})
	}
	return []cursorproto.Parameter{
		{
			ID:      "context",
			Name:    "Context",
			Tooltip: "Context size used to trigger conversation compaction.",
			Enums:   ctxValues,
		},
		{
			ID:        "reasoning",
			Name:      "Effort",
			Tooltip:   "Effort the model uses to generate its response.",
			Enums:     effortValues,
			Cycleable: true,
		},
		{
			ID:      "fast",
			Name:    "Fast",
			Tooltip: "Significantly faster but consumes more usage",
			Bools: []cursorproto.BoolValue{
				{Value: "false"},
				{Value: "true", DisplayName: "Fast", Increases: true},
			},
		},
	}
}

func modelVariants(name, displayName, tooltip string, contexts []contextOption, defCtx, defEffort string) []cursorproto.Variant {
	out := make([]cursorproto.Variant, 0, len(contexts)*len(efforts)*2)
	for _, c := range contexts {
		for _, e := range efforts {
			for _, fast := range []bool{false, true} {
				var suffix []string
				if c.Value != "200k" {
					suffix = append(suffix, c.DisplayName)
				}
				suffix = append(suffix, e.DisplayName)
				if fast {
					suffix = append(suffix, "Fast")
				}
				shown := displayName
				if len(suffix) > 0 {
					shown = displayName + ` <span style="color: var(--cursor-text-tertiary);">` + strings.Join(suffix, " ") + `</span>`
				}
				fastStr := "false"
				if fast {
					fastStr = "true"
				}
				slug := name + "-" + c.Value + "-" + e.Value
				if fast {
					slug += "-fast"
				}
				out = append(out, cursorproto.Variant{
					Params: []cursorproto.ParameterValue{
						{ID: "context", Value: c.Value},
						{ID: "reasoning", Value: e.Value},
						{ID: "fast", Value: fastStr},
					},
					DisplayName:    shown,
					IsDefault:      c.Value == defCtx && e.Value == defEffort && !fast,
					Tooltip:        tooltip,
					PickerName:     shown,
					Representation: name + "[context=" + c.Value + ",reasoning=" + e.Value + ",fast=" + fastStr + "]",
					LegacySlug:     slug,
				})
			}
		}
	}
	return out
}

func availableModel(m Model) cursorproto.AvailableModel {
	contexts := contextOptions(m.Entry.Context)
	defCtx := defaultContext(m.Entry.Context)
	tooltip := m.Name
	if m.Entry.Provider != nil && m.Entry.Provider.Name != "" {
		tooltip = m.Name + " · " + m.Entry.Provider.Name
	}
	return cursorproto.AvailableModel{
		Name:             m.Hash,
		DisplayName:      m.Name,
		Tooltip:          tooltip,
		VendorName:       "cursor",
		SupportsImages:   m.Entry.Images,
		SupportsThinking: true,
		Parameters:       parameterDefs(contexts),
		Variants:         modelVariants(m.Hash, m.Name, tooltip, contexts, defCtx, "high"),
	}
}

// EncodeAvailableModels is Cursor's aiserver AvailableModelsResponse.
func EncodeAvailableModels(models []Model) []byte {
	list := make([]cursorproto.AvailableModel, 0, len(models))
	for _, m := range models {
		list = append(list, availableModel(m))
	}
	return cursorproto.EncodeAvailableModels(list)
}

func modelDetails(m Model) *agentv1.ModelDetails {
	return &agentv1.ModelDetails{
		ModelId:          m.Hash,
		DisplayModelId:   m.Hash,
		DisplayName:      m.Name,
		DisplayNameShort: m.Name,
		ThinkingDetails:  &agentv1.ThinkingDetails{},
		Credentials: &agentv1.ModelDetails_ApiKeyCredentials{
			ApiKeyCredentials: &agentv1.ApiKeyCredentials{ApiKey: cliLocalModelAPIKey},
		},
	}
}

// EncodeUsableModels is agent.v1.GetUsableModelsResponse.
func EncodeUsableModels(models []Model) ([]byte, error) {
	resp := &agentv1.GetUsableModelsResponse{}
	for _, m := range models {
		resp.Models = append(resp.Models, modelDetails(m))
	}
	return proto.Marshal(resp)
}

// EncodeDefaultModelForCLI is agent.v1.GetDefaultModelForCliResponse.
func EncodeDefaultModelForCLI(models []Model) ([]byte, error) {
	resp := &agentv1.GetDefaultModelForCliResponse{}
	if len(models) > 0 {
		resp.Model = modelDetails(models[0])
	}
	return proto.Marshal(resp)
}
