package serviceclient

import (
	"context"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
)

func extensionStatusFromProto(st *contracts.ExtensionStatus) ext.Status {
	if st == nil {
		return ext.Status{}
	}
	out := ext.Status{
		Path: st.GetPath(), Name: st.GetName(), Description: st.GetDescription(),
		Type: ext.ManifestType(st.GetType()), Version: st.GetVersion(),
		APIVersion:  int(st.GetApiVersion()),
		Permissions: append([]string{}, st.GetPermissions()...),
		Events:      append([]string{}, st.GetEvents()...),
		Scope:       ext.Scope{Children: st.GetScopeChildren()},
		Enabled:     st.GetEnabled(), Trusted: st.GetTrusted(),
		HTTPAllowlist: append([]string{}, st.GetHttpAllowlist()...),
		Error:         st.GetError(),
	}
	if rev := st.GetRevision(); rev != nil {
		info := &ext.RevisionInfo{
			SourceKind: rev.GetSourceKind(), Source: rev.GetSource(),
			Location: rev.GetLocation(), Pin: rev.GetPin(),
			ContentHash: rev.GetContentHash(),
		}
		if rev.GetInstalledAt() != nil {
			info.InstalledAt = rev.GetInstalledAt().AsTime()
		}
		if rev.GetCommittedAt() != nil {
			info.CommittedAt = rev.GetCommittedAt().AsTime()
		}
		out.Revision = info
	}
	for _, p := range st.GetParams() {
		out.Params = append(out.Params, ext.ParamStatus{
			Name: p.GetName(), Type: ext.ParamType(p.GetType()), Required: p.GetRequired(),
			HasDefault: p.GetHasDefault(), Default: valueFromProto(p.GetDefaultValue()),
			Description: p.GetDescription(), HasValue: p.GetHasValue(),
			Value: valueFromProto(p.GetValue()), HasEffective: p.GetHasEffective(),
			Effective: valueFromProto(p.GetEffective()),
		})
	}
	return out
}

func valueFromProto(value *contracts.Value) any {
	if value == nil {
		return nil
	}
	switch kind := value.Kind.(type) {
	case *contracts.Value_StringValue:
		return kind.StringValue
	case *contracts.Value_IntegerValue:
		return kind.IntegerValue
	case *contracts.Value_NumberValue:
		return kind.NumberValue
	case *contracts.Value_BooleanValue:
		return kind.BooleanValue
	default:
		return nil
	}
}

func valueToProto(value any) *contracts.Value {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return &contracts.Value{Kind: &contracts.Value_StringValue{StringValue: v}}
	case int64:
		return &contracts.Value{Kind: &contracts.Value_IntegerValue{IntegerValue: v}}
	case float64:
		return &contracts.Value{Kind: &contracts.Value_NumberValue{NumberValue: v}}
	case bool:
		return &contracts.Value{Kind: &contracts.Value_BooleanValue{BooleanValue: v}}
	default:
		return nil
	}
}

func configPatchToProto(patch ext.ConfigPatch) *contracts.ExtensionConfigPatch {
	out := &contracts.ExtensionConfigPatch{}
	if patch.Enabled != nil {
		value := *patch.Enabled
		out.Enabled = &value
	}
	if patch.Trusted != nil {
		value := *patch.Trusted
		out.Trusted = &value
	}
	if patch.Allowlist != nil {
		out.Allowlist = &contracts.AllowlistPatch{Entries: append([]string{}, (*patch.Allowlist)...)}
	}
	if len(patch.Params) > 0 {
		out.Params = make(map[string]*contracts.ParamPatch, len(patch.Params))
		for name, paramPatch := range patch.Params {
			if paramPatch.Reset {
				out.Params[name] = &contracts.ParamPatch{}
				continue
			}
			out.Params[name] = &contracts.ParamPatch{Value: valueToProto(paramPatch.Value)}
		}
	}
	return out
}

// ListExtensions returns all extensions known to core.
func (c *Client) ListExtensions(ctx context.Context) ([]ext.Status, error) {
	resp, err := c.Extensions.ListExtensions(ctx, &contracts.ListExtensionsRequest{})
	if err != nil {
		return nil, err
	}
	out := make([]ext.Status, len(resp.GetExtensions()))
	for i, item := range resp.GetExtensions() {
		out[i] = extensionStatusFromProto(item)
	}
	return out, nil
}

// GetExtension returns one extension status from core.
func (c *Client) GetExtension(ctx context.Context, path string) (ext.Status, error) {
	resp, err := c.Extensions.GetExtension(ctx, &contracts.GetExtensionRequest{Path: path})
	if err != nil {
		return ext.Status{}, err
	}
	return extensionStatusFromProto(resp.GetExtension()), nil
}

// InstallExtension installs an extension through core.
func (c *Client) InstallExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error) {
	resp, err := c.Extensions.InstallExtension(ctx, &contracts.InstallExtensionRequest{
		Path: req.Path, SourceKind: req.SourceKind, Location: req.Location, Pin: req.Pin,
	})
	if err != nil {
		return ext.Status{}, err
	}
	return extensionStatusFromProto(resp.GetExtension()), nil
}

// UpdateExtension updates an extension through core.
func (c *Client) UpdateExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error) {
	resp, err := c.Extensions.UpdateExtension(ctx, &contracts.UpdateExtensionRequest{
		Path: req.Path, SourceKind: req.SourceKind, Location: req.Location, Pin: req.Pin,
	})
	if err != nil {
		return ext.Status{}, err
	}
	return extensionStatusFromProto(resp.GetExtension()), nil
}

// SetExtensionConfig applies owner config changes through core.
func (c *Client) SetExtensionConfig(ctx context.Context, path string, patch ext.ConfigPatch) (ext.Status, error) {
	resp, err := c.Extensions.SetExtensionConfig(ctx, &contracts.SetExtensionConfigRequest{
		Path: path, Patch: configPatchToProto(patch),
	})
	if err != nil {
		return ext.Status{}, err
	}
	return extensionStatusFromProto(resp.GetExtension()), nil
}

// ListCatalogExtensions lists extensions available in a catalog source.
func (c *Client) ListCatalogExtensions(ctx context.Context, sourceKind, pin string) ([]ext.CatalogEntry, error) {
	resp, err := c.Extensions.ListCatalogExtensions(ctx, &contracts.ListCatalogExtensionsRequest{
		SourceKind: sourceKind, Pin: pin,
	})
	if err != nil {
		return nil, err
	}
	out := make([]ext.CatalogEntry, len(resp.GetEntries()))
	for i, entry := range resp.GetEntries() {
		out[i] = ext.CatalogEntry{
			Path: entry.GetPath(), Name: entry.GetName(), Description: entry.GetDescription(),
			Type: ext.ManifestType(entry.GetType()), Version: entry.GetVersion(),
			APIVersion: int(entry.GetApiVersion()), Error: entry.GetError(),
		}
	}
	return out, nil
}
