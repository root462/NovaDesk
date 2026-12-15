package cursorproto

import "google.golang.org/protobuf/encoding/protowire"

// AppendString appends a length-delimited string field.
func AppendString(b []byte, num protowire.Number, s string) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendString(b, s)
}

// AppendBytes appends a length-delimited bytes field.
func AppendBytes(b []byte, num protowire.Number, v []byte) []byte {
	b = protowire.AppendTag(b, num, protowire.BytesType)
	return protowire.AppendBytes(b, v)
}

// AppendBool appends a varint bool field.
func AppendBool(b []byte, num protowire.Number, v bool) []byte {
	b = protowire.AppendTag(b, num, protowire.VarintType)
	if v {
		return protowire.AppendVarint(b, 1)
	}
	return protowire.AppendVarint(b, 0)
}

// AppendInt32 appends a varint int32 field.
func AppendInt32(b []byte, num protowire.Number, v int32) []byte {
	b = protowire.AppendTag(b, num, protowire.VarintType)
	return protowire.AppendVarint(b, uint64(v))
}

// AppendInt64 appends a varint int64 field.
func AppendInt64(b []byte, num protowire.Number, v int64) []byte {
	b = protowire.AppendTag(b, num, protowire.VarintType)
	return protowire.AppendVarint(b, uint64(v))
}

// EnumValue is one option of an enum model parameter.
type EnumValue struct {
	Value       string
	DisplayName string
}

// BoolValue is one option of a boolean model parameter.
type BoolValue struct {
	Value       string
	DisplayName string
	Increases   bool
}

// Parameter describes one Cursor model picker axis.
type Parameter struct {
	ID        string
	Name      string
	Tooltip   string
	Enums     []EnumValue
	Bools     []BoolValue
	Cycleable bool
}

// ParameterValue selects one value on a variant.
type ParameterValue struct {
	ID    string
	Value string
}

// Variant is one selectable combination of model parameters.
type Variant struct {
	Params         []ParameterValue
	DisplayName    string
	IsMaxMode      bool
	IsDefault      bool
	Tooltip        string
	PickerName     string
	Representation string
	LegacySlug     string
}

// AvailableModel is one entry of Cursor's AvailableModels catalog.
type AvailableModel struct {
	Name             string
	DisplayName      string
	Tooltip          string
	VendorName       string
	ContextTokens    int32
	SupportsImages   bool
	SupportsThinking bool
	Parameters       []Parameter
	Variants         []Variant
}

func encodeTooltip(markdown string) []byte {
	return AppendString(nil, 7, markdown)
}

func encodeParameter(p Parameter) []byte {
	var out []byte
	out = AppendString(out, 1, p.ID)
	out = AppendString(out, 2, p.Name)
	if p.Tooltip != "" {
		out = AppendString(out, 3, p.Tooltip)
	}
	if len(p.Bools) > 0 {
		var values []byte
		for _, v := range p.Bools {
			var entry []byte
			entry = AppendString(entry, 1, v.Value)
			if v.DisplayName != "" {
				entry = AppendString(entry, 2, v.DisplayName)
			}
			if v.Increases {
				entry = AppendBool(entry, 3, true)
			}
			values = AppendBytes(values, 1, entry)
		}
		out = AppendBytes(out, 4, AppendBytes(nil, 1, values))
	} else {
		var values []byte
		for _, v := range p.Enums {
			var entry []byte
			entry = AppendString(entry, 1, v.Value)
			if v.DisplayName != "" {
				entry = AppendString(entry, 2, v.DisplayName)
			}
			values = AppendBytes(values, 1, entry)
		}
		out = AppendBytes(out, 4, AppendBytes(nil, 2, values))
	}
	if p.Cycleable {
		out = AppendBool(out, 5, true)
	}
	return out
}

func encodeVariant(v Variant) []byte {
	var out []byte
	for _, p := range v.Params {
		var pair []byte
		pair = AppendString(pair, 1, p.ID)
		pair = AppendString(pair, 2, p.Value)
		out = AppendBytes(out, 1, pair)
	}
	out = AppendString(out, 2, v.DisplayName)
	if v.IsMaxMode {
		out = AppendBool(out, 3, true)
	}
	if v.IsDefault {
		out = AppendBool(out, 4, true)
		out = AppendBool(out, 5, true)
	}
	if v.Tooltip != "" {
		out = AppendBytes(out, 6, encodeTooltip(v.Tooltip))
	}
	if v.PickerName != "" {
		out = AppendString(out, 8, v.PickerName)
	}
	if v.Representation != "" {
		out = AppendString(out, 9, v.Representation)
	}
	if v.LegacySlug != "" {
		out = AppendString(out, 11, v.LegacySlug)
	}
	return out
}

func encodeAvailableModel(m AvailableModel) []byte {
	var out []byte
	out = AppendString(out, 1, m.Name)
	out = AppendBool(out, 2, true)
	out = AppendBool(out, 5, true) // supports_agent
	out = AppendInt32(out, 6, 0)   // degradation_status
	out = AppendBytes(out, 8, encodeTooltip(m.Tooltip))
	out = AppendBool(out, 9, m.SupportsThinking)
	out = AppendBool(out, 10, m.SupportsImages)
	if m.ContextTokens > 0 {
		out = AppendInt32(out, 15, m.ContextTokens)
	}
	out = AppendBool(out, 14, true) // supports_max_mode
	out = AppendString(out, 17, m.DisplayName)
	out = AppendString(out, 18, m.Name)
	out = AppendBool(out, 19, true) // supports_non_max_mode
	out = AppendBytes(out, 20, encodeTooltip(m.Tooltip))
	out = AppendBool(out, 21, false)
	out = AppendBool(out, 22, true)
	out = AppendString(out, 24, m.DisplayName)
	out = AppendBool(out, 25, true)
	out = AppendBool(out, 26, false)
	for _, p := range m.Parameters {
		out = AppendBytes(out, 29, encodeParameter(p))
	}
	for _, v := range m.Variants {
		out = AppendBytes(out, 30, encodeVariant(v))
		if v.LegacySlug != "" {
			out = AppendString(out, 36, v.LegacySlug)
		}
	}
	out = AppendInt32(out, 38, 1)
	vendor := m.VendorName
	if vendor == "" {
		vendor = "cursor"
	}
	out = AppendString(out, 41, vendor)
	var vendorMsg []byte
	vendorMsg = AppendInt32(vendorMsg, 1, 6)
	vendorMsg = AppendString(vendorMsg, 2, "Cursor")
	out = AppendBytes(out, 42, vendorMsg)
	return out
}

// EncodeAvailableModels builds an aiserver.v1.AvailableModelsResponse:
// field 1 is repeated model_names, field 2 repeated AvailableModel.
func EncodeAvailableModels(models []AvailableModel) []byte {
	var out []byte
	for _, m := range models {
		out = AppendString(out, 1, m.Name)
		out = AppendBytes(out, 2, encodeAvailableModel(m))
	}
	return out
}
