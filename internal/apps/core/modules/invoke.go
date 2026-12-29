package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/iwwwanow/owo/internal/packages/domain"
)

// RouteResponse is the result of matching and executing a module route.
type RouteResponse struct {
	Matched bool
	Status  int
	Headers http.Header
	Body    []byte
}

// ErrInvalidPath reports a malformed request path.
var ErrInvalidPath = domain.ErrInvalidRequestPath

var schemaKeywords = map[string]bool{
	"type": true, "properties": true, "required": true, "additionalProperties": true,
	"items": true, "enum": true, "const": true, "minimum": true, "maximum": true,
	"minLength": true, "maxLength": true, "pattern": true, "minItems": true, "maxItems": true,
}

var validSchemaTypes = map[string]bool{
	"string": true, "number": true, "integer": true, "boolean": true, "object": true, "array": true,
}

type schema struct {
	raw                  map[string]any
	typ                  string
	properties           map[string]*schema
	required             []string
	additionalProperties *bool
	items                *schema
	enum                 []any
	hasConst             bool
	constVal             any
	minimum              *float64
	maximum              *float64
	minLength            *int
	maxLength            *int
	pattern              *regexp.Regexp
	minItems             *int
	maxItems             *int
}

func parseSchemaMap(m map[string]any) (*schema, error) {
	s := &schema{raw: map[string]any{}}
	for k, v := range m {
		if !schemaKeywords[k] {
			return nil, fmt.Errorf("schema: unknown keyword %q", k)
		}
		switch k {
		case "type":
			str, ok := v.(string)
			if !ok || !validSchemaTypes[str] {
				return nil, errors.New("schema: invalid type")
			}
			s.typ = str
			s.raw["type"] = str
		case "properties":
			props, ok := v.(map[string]any)
			if !ok {
				return nil, errors.New("schema: properties must be an object")
			}
			s.properties = make(map[string]*schema, len(props))
			rawProps := map[string]any{}
			for name, rawProp := range props {
				propMap, ok := rawProp.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("schema: property %q must be an object", name)
				}
				ps, err := parseSchemaMap(propMap)
				if err != nil {
					return nil, err
				}
				s.properties[name] = ps
				rawProps[name] = ps.raw
			}
			s.raw["properties"] = rawProps
		case "required":
			arr, ok := v.([]any)
			if !ok {
				return nil, errors.New("schema: required must be an array")
			}
			req := make([]string, 0, len(arr))
			for _, item := range arr {
				str, ok := item.(string)
				if !ok {
					return nil, errors.New("schema: required entries must be strings")
				}
				req = append(req, str)
			}
			s.required = req
			s.raw["required"] = req
		case "additionalProperties":
			b, ok := v.(bool)
			if !ok {
				return nil, errors.New("schema: additionalProperties must be boolean")
			}
			s.additionalProperties = &b
			s.raw["additionalProperties"] = b
		case "items":
			sub, ok := v.(map[string]any)
			if !ok {
				return nil, errors.New("schema: items must be an object")
			}
			it, err := parseSchemaMap(sub)
			if err != nil {
				return nil, err
			}
			s.items = it
			s.raw["items"] = it.raw
		case "enum":
			arr, ok := v.([]any)
			if !ok || len(arr) == 0 {
				return nil, errors.New("schema: enum must be a non-empty array")
			}
			s.enum = append([]any(nil), arr...)
			s.raw["enum"] = append([]any(nil), arr...)
		case "const":
			s.hasConst = true
			s.constVal = v
			s.raw["const"] = v
		case "minimum", "maximum":
			num, ok := numberOf(v)
			if !ok {
				return nil, fmt.Errorf("schema: %s must be a number", k)
			}
			if k == "minimum" {
				s.minimum = &num
			} else {
				s.maximum = &num
			}
			s.raw[k] = num
		case "minLength", "maxLength", "minItems", "maxItems":
			n, ok := intOf(v)
			if !ok || n < 0 {
				return nil, fmt.Errorf("schema: %s must be a non-negative integer", k)
			}
			switch k {
			case "minLength":
				s.minLength = &n
			case "maxLength":
				s.maxLength = &n
			case "minItems":
				s.minItems = &n
			case "maxItems":
				s.maxItems = &n
			}
			s.raw[k] = n
		case "pattern":
			str, ok := v.(string)
			if !ok {
				return nil, errors.New("schema: pattern must be a string")
			}
			re, err := regexp.Compile(str)
			if err != nil {
				return nil, fmt.Errorf("schema: invalid pattern: %v", err)
			}
			s.pattern = re
			s.raw["pattern"] = str
		}
	}
	return s, nil
}

func numberOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, false
		}
		return x, true
	case float32:
		return numberOf(float64(x))
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func intOf(v any) (int, bool) {
	f, ok := numberOf(v)
	if !ok || f != math.Trunc(f) || math.Abs(f) > math.MaxInt32 {
		return 0, false
	}
	return int(f), true
}

func jsonEqual(a, b any) bool {
	af, aok := numberOf(a)
	bf, bok := numberOf(b)
	if aok && bok {
		return af == bf
	}
	if aok != bok {
		return false
	}
	return reflectEqual(a, b)
}

func reflectEqual(a, b any) bool {
	switch av := a.(type) {
	case nil:
		return b == nil
	case string:
		bv, ok := b.(string)
		return ok && av == bv
	case bool:
		bv, ok := b.(bool)
		return ok && av == bv
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !jsonEqual(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, v := range av {
			ov, exists := bv[k]
			if !exists || !jsonEqual(v, ov) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (s *schema) validate(v any) error {
	if s == nil {
		return nil
	}
	if s.hasConst && !jsonEqual(v, s.constVal) {
		return errors.New("value does not match const")
	}
	if len(s.enum) > 0 {
		found := false
		for _, e := range s.enum {
			if jsonEqual(v, e) {
				found = true
				break
			}
		}
		if !found {
			return errors.New("value is not in enum")
		}
	}
	switch s.typ {
	case "string":
		str, ok := v.(string)
		if !ok {
			return errors.New("expected string")
		}
		length := len([]rune(str))
		if s.minLength != nil && length < *s.minLength {
			return errors.New("string too short")
		}
		if s.maxLength != nil && length > *s.maxLength {
			return errors.New("string too long")
		}
		if s.pattern != nil && !s.pattern.MatchString(str) {
			return errors.New("string does not match pattern")
		}
	case "number", "integer":
		f, ok := numberOf(v)
		if !ok {
			return errors.New("expected number")
		}
		if s.typ == "integer" && f != math.Trunc(f) {
			return errors.New("expected integer")
		}
		if s.minimum != nil && f < *s.minimum {
			return errors.New("below minimum")
		}
		if s.maximum != nil && f > *s.maximum {
			return errors.New("above maximum")
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return errors.New("expected boolean")
		}
	case "object":
		obj, ok := v.(map[string]any)
		if !ok {
			return errors.New("expected object")
		}
		for _, req := range s.required {
			if _, exists := obj[req]; !exists {
				return fmt.Errorf("missing required field %q", req)
			}
		}
		for key, val := range obj {
			if ps, ok := s.properties[key]; ok {
				if err := ps.validate(val); err != nil {
					return fmt.Errorf("%s: %w", key, err)
				}
				continue
			}
			if s.additionalProperties != nil && !*s.additionalProperties {
				return fmt.Errorf("additional property %q is not allowed", key)
			}
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			return errors.New("expected array")
		}
		if s.minItems != nil && len(arr) < *s.minItems {
			return errors.New("array too short")
		}
		if s.maxItems != nil && len(arr) > *s.maxItems {
			return errors.New("array too long")
		}
		if s.items != nil {
			for i, item := range arr {
				if err := s.items.validate(item); err != nil {
					return fmt.Errorf("item %d: %w", i, err)
				}
			}
		}
	}
	return nil
}

type routeParam struct {
	name        string
	in          string
	required    bool
	description string
	schema      *schema
}

type routeResponse struct {
	description string
	schema      *schema
}

type pathSeg struct {
	literal string
	param   string
}

type route struct {
	method      string
	path        string
	fullPath    string
	summary     string
	description string
	tags        []string
	params      []routeParam
	body        *schema
	responses   map[string]routeResponse
	handler     *lua.LFunction
	segments    []pathSeg
	module      *module
}

var (
	routeLiteralPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
	paramIdentPattern   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	allowedRouteMethods = map[string]bool{
		"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
	}
	reservedFirstSegments = map[string]bool{
		"admin": true, "backup": true, "assets": true, "cache": true,
		"robots.txt": true, "sitemap.xml": true, "openapi.json": true,
	}
)

func parseRoutePath(p string) ([]pathSeg, []string, error) {
	if p == "" || p[0] != '/' {
		return nil, nil, errors.New("route path must start with /")
	}
	if p == "/" {
		return nil, nil, nil
	}
	if strings.HasSuffix(p, "/") {
		return nil, nil, errors.New("route path must not end with /")
	}
	raw := strings.Split(p[1:], "/")
	segs := make([]pathSeg, 0, len(raw))
	var placeholders []string
	seen := map[string]bool{}
	for i, seg := range raw {
		if seg == "" {
			return nil, nil, errors.New("route path has an empty segment")
		}
		if i == 0 && reservedFirstSegments[strings.ToLower(seg)] {
			return nil, nil, fmt.Errorf("route path uses reserved segment %q", seg)
		}
		if strings.HasPrefix(seg, "{") || strings.HasSuffix(seg, "}") {
			if len(seg) < 3 || seg[0] != '{' || seg[len(seg)-1] != '}' {
				return nil, nil, fmt.Errorf("invalid path parameter %q", seg)
			}
			name := seg[1 : len(seg)-1]
			if !paramIdentPattern.MatchString(name) {
				return nil, nil, fmt.Errorf("invalid path parameter %q", seg)
			}
			if seen[name] {
				return nil, nil, fmt.Errorf("duplicate path parameter %q", name)
			}
			seen[name] = true
			segs = append(segs, pathSeg{param: name})
			placeholders = append(placeholders, name)
			continue
		}
		if seg == "." || seg == ".." || !routeLiteralPattern.MatchString(seg) {
			return nil, nil, fmt.Errorf("invalid route segment %q", seg)
		}
		segs = append(segs, pathSeg{literal: seg})
	}
	return segs, placeholders, nil
}

func parseParam(name string, tbl *lua.LTable) (routeParam, error) {
	schemaMap := map[string]any{}
	required := false
	description := ""
	var firstErr error
	tbl.ForEach(func(k, v lua.LValue) {
		if firstErr != nil {
			return
		}
		ks, ok := k.(lua.LString)
		if !ok {
			firstErr = fmt.Errorf("parameter %q has non-string key", name)
			return
		}
		key := string(ks)
		switch key {
		case "required":
			b, ok := v.(lua.LBool)
			if !ok {
				firstErr = fmt.Errorf("parameter %q: required must be boolean", name)
				return
			}
			required = bool(b)
		case "description":
			s, ok := v.(lua.LString)
			if !ok {
				firstErr = fmt.Errorf("parameter %q: description must be string", name)
				return
			}
			description = string(s)
		default:
			if !schemaKeywords[key] {
				firstErr = fmt.Errorf("parameter %q: unknown keyword %q", name, key)
				return
			}
			gv, err := luaToGo(v)
			if err != nil {
				firstErr = fmt.Errorf("parameter %q: %v", name, err)
				return
			}
			schemaMap[key] = gv
		}
	})
	if firstErr != nil {
		return routeParam{}, firstErr
	}
	if _, ok := schemaMap["type"]; !ok {
		schemaMap["type"] = "string"
	}
	sc, err := parseSchemaMap(schemaMap)
	if err != nil {
		return routeParam{}, err
	}
	if sc.typ == "object" || sc.typ == "array" {
		return routeParam{}, fmt.Errorf("parameter %q must have a scalar type", name)
	}
	return routeParam{name: name, required: required, description: description, schema: sc}, nil
}

func declareRoute(m *module, arg *lua.LTable) error {
	fields := map[string]lua.LValue{}
	var fieldErr error
	arg.ForEach(func(k, v lua.LValue) {
		if fieldErr != nil {
			return
		}
		ks, ok := k.(lua.LString)
		if !ok {
			fieldErr = errors.New("route fields must have string keys")
			return
		}
		switch string(ks) {
		case "method", "path", "summary", "description", "tags", "params", "body", "responses", "handler":
			fields[string(ks)] = v
		default:
			fieldErr = fmt.Errorf("route: unknown field %q", ks)
		}
	})
	if fieldErr != nil {
		return fieldErr
	}
	methodVal, ok := fields["method"]
	if !ok {
		return errors.New("route: method is required")
	}
	methodStr, ok := methodVal.(lua.LString)
	if !ok {
		return errors.New("route: method must be a string")
	}
	method := strings.ToUpper(string(methodStr))
	if !allowedRouteMethods[method] {
		return fmt.Errorf("route: unsupported method %q", method)
	}
	pathVal, ok := fields["path"]
	if !ok {
		return errors.New("route: path is required")
	}
	pathStr, ok := pathVal.(lua.LString)
	if !ok {
		return errors.New("route: path must be a string")
	}
	routePath := string(pathStr)
	segs, placeholders, err := parseRoutePath(routePath)
	if err != nil {
		return err
	}
	handlerVal, ok := fields["handler"]
	if !ok {
		return errors.New("route: handler is required")
	}
	handler, ok := handlerVal.(*lua.LFunction)
	if !ok {
		return errors.New("route: handler must be a function")
	}
	r := &route{
		method:    method,
		path:      routePath,
		handler:   handler,
		module:    m,
		responses: map[string]routeResponse{},
	}
	if v, ok := fields["summary"]; ok {
		s, ok := v.(lua.LString)
		if !ok {
			return errors.New("route: summary must be a string")
		}
		r.summary = string(s)
	}
	if v, ok := fields["description"]; ok {
		s, ok := v.(lua.LString)
		if !ok {
			return errors.New("route: description must be a string")
		}
		r.description = string(s)
	}
	if v, ok := fields["tags"]; ok {
		gv, err := luaToGo(v)
		if err != nil {
			return fmt.Errorf("route: tags: %v", err)
		}
		arr, ok := gv.([]any)
		if !ok {
			return errors.New("route: tags must be an array of strings")
		}
		r.tags = make([]string, 0, len(arr))
		for _, item := range arr {
			s, ok := item.(string)
			if !ok {
				return errors.New("route: tags must be strings")
			}
			r.tags = append(r.tags, s)
		}
	}
	paramMap := map[string]*routeParam{}
	if v, ok := fields["params"]; ok && v != lua.LNil {
		tbl, ok := v.(*lua.LTable)
		if !ok {
			return errors.New("route: params must be a table")
		}
		var perr error
		tbl.ForEach(func(k, val lua.LValue) {
			if perr != nil {
				return
			}
			ks, ok := k.(lua.LString)
			if !ok {
				perr = errors.New("route: param names must be strings")
				return
			}
			ptbl, ok := val.(*lua.LTable)
			if !ok {
				perr = fmt.Errorf("route: param %q must be a table", ks)
				return
			}
			p, err := parseParam(string(ks), ptbl)
			if err != nil {
				perr = err
				return
			}
			paramMap[string(ks)] = &p
		})
		if perr != nil {
			return perr
		}
	}
	for _, placeholder := range placeholders {
		if p, ok := paramMap[placeholder]; ok {
			p.in = "path"
			p.required = true
		} else {
			sc, _ := parseSchemaMap(map[string]any{"type": "string"})
			paramMap[placeholder] = &routeParam{name: placeholder, in: "path", required: true, schema: sc}
		}
	}
	r.params = make([]routeParam, 0, len(paramMap))
	for _, p := range paramMap {
		if p.in == "" {
			p.in = "query"
		}
		r.params = append(r.params, *p)
	}
	sort.Slice(r.params, func(i, j int) bool { return r.params[i].name < r.params[j].name })
	if v, ok := fields["body"]; ok && v != lua.LNil {
		gv, err := luaToGo(v)
		if err != nil {
			return fmt.Errorf("route: body: %v", err)
		}
		mp, ok := gv.(map[string]any)
		if !ok {
			return errors.New("route: body must be a schema object")
		}
		sc, err := parseSchemaMap(mp)
		if err != nil {
			return fmt.Errorf("route: body: %w", err)
		}
		r.body = sc
	}
	if v, ok := fields["responses"]; ok && v != lua.LNil {
		tbl, ok := v.(*lua.LTable)
		if !ok {
			return errors.New("route: responses must be a table")
		}
		var rerr error
		tbl.ForEach(func(k, val lua.LValue) {
			if rerr != nil {
				return
			}
			var code string
			switch kv := k.(type) {
			case lua.LNumber:
				f := float64(kv)
				if f != math.Trunc(f) || f < 100 || f > 599 {
					rerr = errors.New("route: invalid response status")
					return
				}
				code = strconv.Itoa(int(f))
			case lua.LString:
				s := string(kv)
				if s == "default" {
					code = s
				} else {
					n, err := strconv.Atoi(s)
					if err != nil || n < 100 || n > 599 {
						rerr = errors.New("route: invalid response status")
						return
					}
					code = strconv.Itoa(n)
				}
			default:
				rerr = errors.New("route: invalid response status key")
				return
			}
			rtbl, ok := val.(*lua.LTable)
			if !ok {
				rerr = errors.New("route: response must be a table")
				return
			}
			decl := routeResponse{}
			rtbl.ForEach(func(rk, rv lua.LValue) {
				if rerr != nil {
					return
				}
				rks, ok := rk.(lua.LString)
				if !ok {
					rerr = errors.New("route: response fields must have string keys")
					return
				}
				switch string(rks) {
				case "description":
					s, ok := rv.(lua.LString)
					if !ok {
						rerr = errors.New("route: response description must be a string")
						return
					}
					decl.description = string(s)
				case "schema":
					gv, err := luaToGo(rv)
					if err != nil {
						rerr = fmt.Errorf("route: response schema: %v", err)
						return
					}
					mp, ok := gv.(map[string]any)
					if !ok {
						rerr = errors.New("route: response schema must be an object")
						return
					}
					sc, err := parseSchemaMap(mp)
					if err != nil {
						rerr = fmt.Errorf("route: response schema: %w", err)
						return
					}
					decl.schema = sc
				default:
					rerr = fmt.Errorf("route: unknown response field %q", rks)
				}
			})
			if rerr != nil {
				return
			}
			if decl.description == "" && decl.schema == nil {
				rerr = errors.New("route: response requires description or schema")
				return
			}
			r.responses[code] = decl
		})
		if rerr != nil {
			return rerr
		}
	}
	scopeSegs := strings.Split(m.scope, "/")
	allSegs := make([]pathSeg, 0, len(scopeSegs)+len(segs))
	for _, s := range scopeSegs {
		allSegs = append(allSegs, pathSeg{literal: s})
	}
	allSegs = append(allSegs, segs...)
	r.segments = allSegs
	parts := make([]string, 0, len(allSegs))
	for _, s := range allSegs {
		if s.param != "" {
			parts = append(parts, "{"+s.param+"}")
		} else {
			parts = append(parts, s.literal)
		}
	}
	r.fullPath = "/" + strings.Join(parts, "/")
	key := method + " " + r.fullPath
	if m.routeKeys[key] {
		return fmt.Errorf("route: duplicate route %s %s", method, r.fullPath)
	}
	m.routeKeys[key] = true
	m.routes = append(m.routes, r)
	return nil
}

func splitPath(p string) []string {
	if p == "/" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(p, "/"), "/")
}

func matchRoutePath(rt *route, path string) (map[string]string, bool) {
	segs := splitPath(path)
	if len(segs) != len(rt.segments) {
		return nil, false
	}
	var params map[string]string
	for i, ps := range rt.segments {
		seg := segs[i]
		if ps.param != "" {
			if seg == "" {
				return nil, false
			}
			if params == nil {
				params = map[string]string{}
			}
			params[ps.param] = seg
		} else if ps.literal != seg {
			return nil, false
		}
	}
	return params, true
}

func coerceParam(typ, raw string) (any, error) {
	switch typ {
	case "", "string":
		return raw, nil
	case "integer":
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, err
		}
		return float64(n), nil
	case "number":
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("invalid number")
		}
		return f, nil
	case "boolean":
		switch raw {
		case "true":
			return true, nil
		case "false":
			return false, nil
		default:
			return nil, errors.New("invalid boolean")
		}
	default:
		return nil, errors.New("unsupported parameter type")
	}
}

func jsonErrorResponse(status int, message string, headers http.Header) RouteResponse {
	h := make(http.Header)
	for k, vals := range headers {
		for _, v := range vals {
			h.Add(k, v)
		}
	}
	h.Set("Content-Type", "application/json")
	body, _ := json.Marshal(map[string]any{"error": message})
	return RouteResponse{Matched: true, Status: status, Headers: h, Body: body}
}

// Invoke matches and executes a module route for the request.
func (r *Runtime) Invoke(ctx context.Context, method, path string, query url.Values, body []byte) (RouteResponse, error) {
	if err := domain.ValidateRequestPath(path); err != nil {
		return RouteResponse{}, err
	}
	method = strings.ToUpper(method)
	r.mu.RLock()
	defer r.mu.RUnlock()
	var matches []*route
	var captured []map[string]string
	for _, rt := range r.routes {
		if params, ok := matchRoutePath(rt, path); ok {
			matches = append(matches, rt)
			captured = append(captured, params)
		}
	}
	if len(matches) == 0 {
		return RouteResponse{Matched: false}, nil
	}
	var selected *route
	var selectedParams map[string]string
	allowSet := map[string]bool{}
	for i, rt := range matches {
		allowSet[rt.method] = true
		if rt.method == method && selected == nil {
			selected = rt
			selectedParams = captured[i]
		}
	}
	if selected == nil {
		allow := make([]string, 0, len(allowSet))
		for m := range allowSet {
			allow = append(allow, m)
		}
		sort.Strings(allow)
		h := make(http.Header)
		h.Set("Allow", strings.Join(allow, ", "))
		return jsonErrorResponse(405, "method not allowed", h), nil
	}
	return r.invokeRoute(ctx, selected, path, query, body, selectedParams), nil
}

func (r *Runtime) invokeRoute(ctx context.Context, rt *route, path string, query url.Values, body []byte, pathParams map[string]string) RouteResponse {
	m := rt.module
	if len(body) > r.limits.MaxRequestBytes {
		r.reportError(m.scope, "runtime_error", "request body too large")
		return jsonErrorResponse(413, "request body too large", nil)
	}
	paramVals := map[string]any{}
	for _, p := range rt.params {
		var raw string
		var present bool
		if p.in == "path" && pathParams != nil {
			raw, present = pathParams[p.name]
		} else if p.in == "query" && query != nil {
			if vals := query[p.name]; len(vals) > 0 {
				raw = vals[0]
				present = true
			}
		}
		if !present {
			if p.required {
				return jsonErrorResponse(400, "missing parameter: "+p.name, nil)
			}
			continue
		}
		val, err := coerceParam(p.schema.typ, raw)
		if err != nil {
			return jsonErrorResponse(400, "invalid parameter: "+p.name, nil)
		}
		if err := p.schema.validate(val); err != nil {
			return jsonErrorResponse(400, "invalid parameter: "+p.name, nil)
		}
		paramVals[p.name] = val
	}
	var parsedBody any
	hasBody := len(body) > 0
	if hasBody && (rt.method == "POST" || rt.method == "PUT" || rt.method == "PATCH" || rt.body != nil) {
		if err := json.Unmarshal(body, &parsedBody); err != nil {
			return jsonErrorResponse(400, "invalid JSON body", nil)
		}
	}
	if rt.body != nil {
		if err := rt.body.validate(parsedBody); err != nil {
			return jsonErrorResponse(400, "invalid request body", nil)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.state == nil {
		return jsonErrorResponse(500, "internal error", nil)
	}
	L := m.state
	reqTbl := L.NewTable()
	reqTbl.RawSetString("method", lua.LString(rt.method))
	reqTbl.RawSetString("path", lua.LString(path))
	paramsTbl := L.NewTable()
	for k, v := range paramVals {
		paramsTbl.RawSetString(k, goToLua(L, v))
	}
	reqTbl.RawSetString("params", paramsTbl)
	queryTbl := L.NewTable()
	for k, vals := range query {
		if len(vals) > 0 {
			queryTbl.RawSetString(k, lua.LString(vals[0]))
		}
	}
	reqTbl.RawSetString("query", queryTbl)
	if hasBody && parsedBody != nil {
		reqTbl.RawSetString("body", goToLua(L, parsedBody))
	} else {
		reqTbl.RawSetString("body", lua.LNil)
	}
	tc := newExecContext(ctx, r.limits)
	defer tc.Close()
	m.execCtx = tc
	defer func() { m.execCtx = nil }()
	L.SetContext(tc)
	defer L.SetContext(context.Background())
	ret, err := callLua(L, rt.handler, reqTbl)
	if err != nil {
		r.reportError(m.scope, "runtime_error", "handler failed: "+err.Error())
		if execErr := tc.err(); execErr != nil {
			if errors.Is(execErr, errInstructionLimit) {
				return jsonErrorResponse(500, "instruction limit exceeded", nil)
			}
			return jsonErrorResponse(504, "request timeout", nil)
		}
		return jsonErrorResponse(500, "internal error", nil)
	}
	if tbl, ok := ret.(*lua.LTable); ok {
		if marker := tbl.RawGetString("__owo_error"); marker == lua.LTrue {
			status := 500
			if num, ok := tbl.RawGetString("status").(lua.LNumber); ok {
				status = int(float64(num))
			}
			if status < 100 || status > 599 {
				status = 500
			}
			message := "error"
			if msg, ok := tbl.RawGetString("message").(lua.LString); ok && string(msg) != "" {
				message = string(msg)
			}
			return jsonErrorResponse(status, message, nil)
		}
	}
	val, err := luaToGo(ret)
	if err != nil {
		r.reportError(m.scope, "runtime_error", "invalid response value: "+err.Error())
		return jsonErrorResponse(500, "internal error", nil)
	}
	decl, ok := rt.responses["200"]
	if !ok {
		decl, ok = rt.responses["default"]
	}
	if ok && decl.schema != nil {
		if err := decl.schema.validate(val); err != nil {
			r.reportError(m.scope, "runtime_error", "invalid response: "+err.Error())
			return jsonErrorResponse(500, "internal error", nil)
		}
	}
	data, err := json.Marshal(val)
	if err != nil {
		r.reportError(m.scope, "runtime_error", "encode response failed")
		return jsonErrorResponse(500, "internal error", nil)
	}
	if len(data) > r.limits.MaxResponseBytes {
		r.reportError(m.scope, "runtime_error", "response body too large")
		return jsonErrorResponse(500, "internal error", nil)
	}
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	return RouteResponse{Matched: true, Status: 200, Headers: h, Body: data}
}
