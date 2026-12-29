package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/iwwwanow/owo/internal/packages/domain"
	ext "github.com/iwwwanow/owo/internal/packages/extensions"
	"github.com/iwwwanow/owo/internal/packages/layout"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const extensionWriteTimeout = 10 * time.Minute

// ExtensionClient is the extension management gRPC surface used by gateway.
type ExtensionClient interface {
	ListExtensions(ctx context.Context) ([]ext.Status, error)
	GetExtension(ctx context.Context, path string) (ext.Status, error)
	InstallExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error)
	UpdateExtension(ctx context.Context, req ext.InstallRequest) (ext.Status, error)
	SetExtensionConfig(ctx context.Context, path string, patch ext.ConfigPatch) (ext.Status, error)
	ListCatalogExtensions(ctx context.Context, sourceKind, pin string) ([]ext.CatalogEntry, error)
}

type extensionScope struct {
	Children bool `json:"children"`
}

type extensionRevision struct {
	SourceKind  string `json:"sourceKind"`
	Source      string `json:"source"`
	Location    string `json:"location"`
	Pin         string `json:"pin"`
	ContentHash string `json:"contentHash"`
	InstalledAt string `json:"installedAt"`
	CommittedAt string `json:"committedAt"`
}

type extensionParamStatus struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	Required     bool   `json:"required"`
	HasDefault   bool   `json:"hasDefault"`
	Default      any    `json:"default"`
	Description  string `json:"description"`
	HasValue     bool   `json:"hasValue"`
	Value        any    `json:"value"`
	HasEffective bool   `json:"hasEffective"`
	Effective    any    `json:"effective"`
}

type extensionStatus struct {
	Path          string                 `json:"path"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	Type          string                 `json:"type"`
	Version       string                 `json:"version"`
	APIVersion    int                    `json:"apiVersion"`
	Permissions   []string               `json:"permissions"`
	Events        []string               `json:"events"`
	Scope         extensionScope         `json:"scope"`
	Enabled       bool                   `json:"enabled"`
	Trusted       bool                   `json:"trusted"`
	HTTPAllowlist []string               `json:"httpAllowlist"`
	Params        []extensionParamStatus `json:"params"`
	Revision      *extensionRevision     `json:"revision,omitempty"`
	Error         string                 `json:"error"`
}

type extensionInstallRequest struct {
	Path       string `json:"path"`
	SourceKind string `json:"sourceKind"`
	Location   string `json:"location"`
	Pin        string `json:"pin"`
}

type extensionCatalogEntry struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Version     string `json:"version"`
	APIVersion  int    `json:"apiVersion"`
	Error       string `json:"error"`
}

type extensionConfigPatch struct {
	Enabled   *bool          `json:"enabled,omitempty"`
	Trusted   *bool          `json:"trusted,omitempty"`
	Allowlist *[]string      `json:"allowlist,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
}

func formatExtensionTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func extensionStatusToDTO(item ext.Status) extensionStatus {
	dto := extensionStatus{
		Path: item.Path, Name: item.Name, Description: item.Description,
		Type: string(item.Type), Version: item.Version, APIVersion: item.APIVersion,
		Permissions: append([]string{}, item.Permissions...),
		Events:      append([]string{}, item.Events...),
		Scope:       extensionScope{Children: item.Scope.Children},
		Enabled:     item.Enabled, Trusted: item.Trusted,
		HTTPAllowlist: append([]string{}, item.HTTPAllowlist...),
		Params:        make([]extensionParamStatus, 0, len(item.Params)),
		Error:         item.Error,
	}
	for _, p := range item.Params {
		dto.Params = append(dto.Params, extensionParamStatus{
			Name: p.Name, Type: string(p.Type), Required: p.Required,
			HasDefault: p.HasDefault, Default: p.Default, Description: p.Description,
			HasValue: p.HasValue, Value: p.Value,
			HasEffective: p.HasEffective, Effective: p.Effective,
		})
	}
	if item.Revision != nil {
		dto.Revision = &extensionRevision{
			SourceKind: item.Revision.SourceKind, Source: item.Revision.Source,
			Location: item.Revision.Location, Pin: item.Revision.Pin,
			ContentHash: item.Revision.ContentHash,
			InstalledAt: formatExtensionTime(item.Revision.InstalledAt),
			CommittedAt: formatExtensionTime(item.Revision.CommittedAt),
		}
	}
	return dto
}

func decodeJSONStrict(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}

func decodeConfigPatch(r *http.Request) (ext.ConfigPatch, error) {
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	var raw map[string]json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return ext.ConfigPatch{}, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return ext.ConfigPatch{}, errors.New("multiple JSON values")
		}
		return ext.ConfigPatch{}, err
	}
	if raw == nil {
		return ext.ConfigPatch{}, errors.New("request body must be a JSON object")
	}
	patch := ext.ConfigPatch{}
	for key, value := range raw {
		switch key {
		case "enabled":
			parsed, err := decodeJSONBool(value, "enabled")
			if err != nil {
				return ext.ConfigPatch{}, err
			}
			patch.Enabled = &parsed
		case "trusted":
			parsed, err := decodeJSONBool(value, "trusted")
			if err != nil {
				return ext.ConfigPatch{}, err
			}
			patch.Trusted = &parsed
		case "allowlist":
			if isJSONNull(value) {
				return ext.ConfigPatch{}, errors.New("allowlist must not be null")
			}
			var entries []string
			if err := json.Unmarshal(value, &entries); err != nil || entries == nil {
				return ext.ConfigPatch{}, errors.New("allowlist must be an array of strings")
			}
			entries = append([]string{}, entries...)
			patch.Allowlist = &entries
		case "params":
			if isJSONNull(value) {
				return ext.ConfigPatch{}, errors.New("params must not be null")
			}
			var params map[string]json.RawMessage
			if err := json.Unmarshal(value, &params); err != nil || params == nil {
				return ext.ConfigPatch{}, errors.New("params must be an object")
			}
			if len(params) > 0 {
				patch.Params = make(map[string]ext.ParamPatch, len(params))
				for name, rawValue := range params {
					if isJSONNull(rawValue) {
						patch.Params[name] = ext.ParamPatch{Reset: true}
						continue
					}
					scalar, err := decodeJSONScalar(rawValue)
					if err != nil {
						return ext.ConfigPatch{}, fmt.Errorf("params.%s: %w", name, err)
					}
					patch.Params[name] = ext.ParamPatch{Value: scalar}
				}
			}
		default:
			return ext.ConfigPatch{}, fmt.Errorf("unknown field %q", key)
		}
	}
	return patch, nil
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func decodeJSONBool(raw json.RawMessage, field string) (bool, error) {
	if isJSONNull(raw) {
		return false, fmt.Errorf("%s must not be null", field)
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, fmt.Errorf("%s must be a boolean", field)
	}
	return value, nil
}

func decodeJSONScalar(raw json.RawMessage) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("multiple JSON values")
	}
	switch v := value.(type) {
	case string:
		return v, nil
	case bool:
		return v, nil
	case json.Number:
		text := v.String()
		if strings.ContainsAny(text, ".eE") {
			number, err := strconv.ParseFloat(text, 64)
			if err != nil {
				return nil, errors.New("invalid number")
			}
			return number, nil
		}
		integer, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, errors.New("invalid integer")
		}
		return integer, nil
	default:
		return nil, errors.New("must be a scalar value")
	}
}

func parseExtensionPath(escaped string) (string, error) {
	if escaped == "" {
		return "", errors.New("extension path is required")
	}
	segments := strings.Split(escaped, "/")
	for i, segment := range segments {
		if segment == "" {
			return "", errors.New("empty path segment")
		}
		decoded, err := url.PathUnescape(segment)
		if err != nil {
			return "", errors.New("invalid URL escape")
		}
		if decoded == "" || decoded == "." || decoded == ".." {
			return "", errors.New("invalid path segment")
		}
		if strings.ContainsAny(decoded, "/\\\x00") {
			return "", errors.New("invalid path segment")
		}
		segments[i] = decoded
	}
	path := strings.Join(segments, "/")
	if err := layout.ValidateUploadsPath(path); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Server) adminMethods(w http.ResponseWriter, r *http.Request, methods []string, next func()) {
	allowed := false
	for _, method := range methods {
		if r.Method == method {
			allowed = true
			break
		}
	}
	if !allowed {
		w.Header().Set("Allow", strings.Join(methods, ", "))
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if !validBearer(r.Header.Get("Authorization"), s.adminToken) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	next()
}

func (s *Server) setExtensionWriteDeadline(w http.ResponseWriter) {
	controller := http.NewResponseController(w)
	if err := controller.SetWriteDeadline(time.Now().Add(extensionWriteTimeout)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		s.logger.Error("extension write deadline error", "error", err)
	}
}

func (s *Server) writeExtensionError(w http.ResponseWriter, r *http.Request, err error) {
	code := status.Code(err)
	switch code {
	case codes.FailedPrecondition:
		http.NotFound(w, r)
	case codes.InvalidArgument:
		http.Error(w, statusMessage(err), http.StatusBadRequest)
	case codes.NotFound:
		http.Error(w, statusMessage(err), http.StatusNotFound)
	case codes.AlreadyExists:
		http.Error(w, statusMessage(err), http.StatusConflict)
	case codes.ResourceExhausted, codes.OutOfRange:
		http.Error(w, statusMessage(err), http.StatusRequestEntityTooLarge)
	default:
		s.logger.Error("extension operation failed", "error", err)
		http.Error(w, "extension operation failed", http.StatusInternalServerError)
	}
}

func (s *Server) handleExtensions(w http.ResponseWriter, r *http.Request) {
	if !s.requireFeature(w, r, domain.FeatureGatewayExtensions) {
		return
	}
	escaped := strings.TrimPrefix(r.URL.EscapedPath(), "/")
	const prefix = "admin/extensions"
	if escaped != prefix && !strings.HasPrefix(escaped, prefix+"/") {
		http.NotFound(w, r)
		return
	}
	if escaped == prefix+"/catalog" {
		if !s.requireFeature(w, r, domain.FeatureGatewayScriptLibrary) {
			return
		}
	}
	if s.adminToken == "" {
		http.NotFound(w, r)
		return
	}
	switch {
	case escaped == prefix:
		s.adminMethods(w, r, []string{http.MethodGet}, func() { s.handleExtensionList(w, r) })
	case escaped == prefix+"/catalog":
		s.adminMethods(w, r, []string{http.MethodGet}, func() { s.handleExtensionCatalog(w, r) })
	case escaped == prefix+"/install":
		s.adminMethods(w, r, []string{http.MethodPost}, func() { s.handleExtensionInstall(w, r) })
	case escaped == prefix+"/update":
		s.adminMethods(w, r, []string{http.MethodPost}, func() { s.handleExtensionUpdate(w, r) })
	case strings.HasPrefix(escaped, prefix+"/item/"):
		remainder := strings.TrimPrefix(escaped, prefix+"/item/")
		s.adminMethods(w, r, []string{http.MethodGet, http.MethodPatch}, func() {
			path, err := parseExtensionPath(remainder)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if r.Method == http.MethodGet {
				s.handleExtensionGet(w, r, path)
				return
			}
			s.handleExtensionPatch(w, r, path)
		})
	default:
		http.NotFound(w, r)
	}
}

// handleExtensionList returns extension statuses.
//
// @Summary  List extensions
// @Description  Lists extensions discovered in uploads. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset or gateway.extensions is inactive.
// @Tags     admin
// @Produce  json
// @Security BearerAuth
// @Success  200  {array}   extensionStatus
// @Failure  401  {string}  string  "unauthorized"
// @Failure  404  {string}  string  "not found"
// @Failure  405  {string}  string  "method not allowed"
// @Failure  500  {string}  string  "internal error"
// @Router   /admin/extensions [get]
func (s *Server) handleExtensionList(w http.ResponseWriter, r *http.Request) {
	s.setExtensionWriteDeadline(w)
	items, err := s.extensions.ListExtensions(r.Context())
	if err != nil {
		s.writeExtensionError(w, r, err)
		return
	}
	out := make([]extensionStatus, len(items))
	for i, item := range items {
		out[i] = extensionStatusToDTO(item)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleExtensionGet returns one extension status.
//
// @Summary  Get extension status
// @Description  Returns one extension status by uploads-relative path. Path segments are URL-escaped.
// @Tags     admin
// @Produce  json
// @Security BearerAuth
// @Param    path  path  string  true  "uploads-relative extension path"
// @Success  200   {object}  extensionStatus
// @Failure  400   {string}  string  "invalid path"
// @Failure  401   {string}  string  "unauthorized"
// @Failure  404   {string}  string  "not found"
// @Failure  405   {string}  string  "method not allowed"
// @Failure  500   {string}  string  "internal error"
// @Router   /admin/extensions/item/{path} [get]
func (s *Server) handleExtensionGet(w http.ResponseWriter, r *http.Request, path string) {
	s.setExtensionWriteDeadline(w)
	item, err := s.extensions.GetExtension(r.Context(), path)
	if err != nil {
		s.writeExtensionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, extensionStatusToDTO(item))
}

// handleExtensionCatalog lists extensions available in a catalog source.
//
// @Summary  List catalog extensions
// @Description  Lists extensions available in the native or community catalog at the requested pin. Requires Authorization: Bearer <ADMIN_TOKEN>; returns 404 when ADMIN_TOKEN is unset, gateway.extensions is inactive, or gateway.script-library is inactive.
// @Tags     admin
// @Produce  json
// @Security BearerAuth
// @Param    source  query  string  true  "catalog source (native or community)"
// @Param    pin     query  string  true  "tag or commit pin"
// @Success  200  {array}   extensionCatalogEntry
// @Failure  400  {string}  string  "invalid request"
// @Failure  401  {string}  string  "unauthorized"
// @Failure  404  {string}  string  "not found"
// @Failure  405  {string}  string  "method not allowed"
// @Failure  413  {string}  string  "limit exceeded"
// @Failure  500  {string}  string  "internal error"
// @Router   /admin/extensions/catalog [get]
func (s *Server) handleExtensionCatalog(w http.ResponseWriter, r *http.Request) {
	s.setExtensionWriteDeadline(w)
	query := r.URL.Query()
	entries, err := s.extensions.ListCatalogExtensions(r.Context(), query.Get("source"), query.Get("pin"))
	if err != nil {
		s.writeExtensionError(w, r, err)
		return
	}
	out := make([]extensionCatalogEntry, len(entries))
	for i, entry := range entries {
		out[i] = extensionCatalogEntry{
			Path: entry.Path, Name: entry.Name, Description: entry.Description,
			Type: string(entry.Type), Version: entry.Version,
			APIVersion: entry.APIVersion, Error: entry.Error,
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleExtensionInstall installs an extension from a local or catalog source.
//
// @Summary  Install an extension
// @Description  Installs a local uploads-relative source directory or native/community catalog extension (with pin) into the target path. Requires Authorization: Bearer <ADMIN_TOKEN>.
// @Tags     admin
// @Accept   json
// @Produce  json
// @Security BearerAuth
// @Param    request  body  extensionInstallRequest  true  "install request"
// @Success  200      {object}  extensionStatus
// @Failure  400      {string}  string  "invalid manifest or request"
// @Failure  401      {string}  string  "unauthorized"
// @Failure  404      {string}  string  "not found"
// @Failure  405      {string}  string  "method not allowed"
// @Failure  409      {string}  string  "target already exists"
// @Failure  413      {string}  string  "limit exceeded"
// @Failure  500      {string}  string  "internal error"
// @Router   /admin/extensions/install [post]
func (s *Server) handleExtensionInstall(w http.ResponseWriter, r *http.Request) {
	s.setExtensionWriteDeadline(w)
	var req extensionInstallRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	item, err := s.extensions.InstallExtension(r.Context(), ext.InstallRequest{
		Path: req.Path, SourceKind: req.SourceKind, Location: req.Location, Pin: req.Pin,
	})
	if err != nil {
		s.writeExtensionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, extensionStatusToDTO(item))
}

// handleExtensionUpdate updates an existing extension.
//
// @Summary  Update an extension
// @Description  Updates an existing extension from a local uploads-relative source or native/community catalog extension with a pin while preserving owner config.
// @Tags     admin
// @Accept   json
// @Produce  json
// @Security BearerAuth
// @Param    request  body  extensionInstallRequest  true  "update request"
// @Success  200      {object}  extensionStatus
// @Failure  400      {string}  string  "invalid manifest or request"
// @Failure  401      {string}  string  "unauthorized"
// @Failure  404      {string}  string  "not found"
// @Failure  405      {string}  string  "method not allowed"
// @Failure  413      {string}  string  "limit exceeded"
// @Failure  500      {string}  string  "internal error"
// @Router   /admin/extensions/update [post]
func (s *Server) handleExtensionUpdate(w http.ResponseWriter, r *http.Request) {
	s.setExtensionWriteDeadline(w)
	var req extensionInstallRequest
	if err := decodeJSONStrict(r, &req); err != nil {
		http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	item, err := s.extensions.UpdateExtension(r.Context(), ext.InstallRequest{
		Path: req.Path, SourceKind: req.SourceKind, Location: req.Location, Pin: req.Pin,
	})
	if err != nil {
		s.writeExtensionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, extensionStatusToDTO(item))
}

// handleExtensionPatch updates owner config for one extension.
//
// @Summary  Update extension owner config
// @Description  Applies enabled/trusted/allowlist/params changes. Missing fields stay unchanged; allowlist [] clears; params.<name> null resets to default; params and allowlist null are rejected.
// @Tags     admin
// @Accept   json
// @Produce  json
// @Security BearerAuth
// @Param    path     path  string                true  "uploads-relative extension path"
// @Param    request  body  extensionConfigPatch  true  "owner config patch"
// @Success  200      {object}  extensionStatus
// @Failure  400      {string}  string  "invalid request or patch"
// @Failure  401      {string}  string  "unauthorized"
// @Failure  404      {string}  string  "not found"
// @Failure  405      {string}  string  "method not allowed"
// @Failure  500      {string}  string  "internal error"
// @Router   /admin/extensions/item/{path} [patch]
func (s *Server) handleExtensionPatch(w http.ResponseWriter, r *http.Request, path string) {
	s.setExtensionWriteDeadline(w)
	patch, err := decodeConfigPatch(r)
	if err != nil {
		http.Error(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}
	item, err := s.extensions.SetExtensionConfig(r.Context(), path, patch)
	if err != nil {
		s.writeExtensionError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, extensionStatusToDTO(item))
}
