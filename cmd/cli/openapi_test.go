package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc"
)

type fakeOpenAPIClient struct {
	spec []byte
	err  error
}

func (f *fakeOpenAPIClient) GetModuleOpenAPI(context.Context) ([]byte, error) {
	return f.spec, f.err
}

type closeCloser struct{ err error }

func (c closeCloser) Close() error { return c.err }

func TestRunOpenAPI(t *testing.T) {
	oldDial := cliOpenAPIDial
	oldGetenv := cliGetenv
	defer func() { cliOpenAPIDial = oldDial; cliGetenv = oldGetenv }()
	cliGetenv = func(string) string { return "" }

	var out bytes.Buffer
	if code := runOpenAPI([]string{"help"}, &out); code != 0 || !strings.Contains(out.String(), "Usage: owo openapi") {
		t.Fatalf("help code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := runOpenAPI([]string{"--base"}, &out); code != 2 {
		t.Fatalf("missing base code=%d", code)
	}
	out.Reset()
	if code := runOpenAPI([]string{"--bad"}, &out); code != 2 {
		t.Fatalf("unknown arg code=%d", code)
	}
	out.Reset()
	cliOpenAPIDial = func(string) (openAPIClient, io.Closer, error) { return nil, nil, errors.New("dial") }
	if code := runOpenAPI(nil, &out); code != 1 {
		t.Fatalf("dial error code=%d", code)
	}
	out.Reset()
	cliOpenAPIDial = func(string) (openAPIClient, io.Closer, error) {
		return &fakeOpenAPIClient{err: errors.New("rpc")}, closeCloser{}, nil
	}
	if code := runOpenAPI(nil, &out); code != 1 {
		t.Fatalf("rpc error code=%d", code)
	}
	out.Reset()
	cliOpenAPIDial = func(string) (openAPIClient, io.Closer, error) {
		return &fakeOpenAPIClient{spec: []byte(`{"paths":{"/m":{}}}`)}, closeCloser{}, nil
	}
	if code := runOpenAPI(nil, &out); code != 0 || !strings.Contains(out.String(), `"/m"`) {
		t.Fatalf("merge code=%d out=%q", code, out.String())
	}
	out.Reset()
	cliOpenAPIDial = func(string) (openAPIClient, io.Closer, error) {
		return &fakeOpenAPIClient{spec: nil}, closeCloser{}, nil
	}
	if code := runOpenAPI(nil, &out); code != 0 || !strings.Contains(out.String(), `"openapi": "3.1.0"`) {
		t.Fatalf("empty fragment code=%d", code)
	}
	out.Reset()
	cliOpenAPIDial = func(string) (openAPIClient, io.Closer, error) {
		return &fakeOpenAPIClient{spec: []byte(`{bad`)}, closeCloser{}, nil
	}
	if code := runOpenAPI(nil, &out); code != 1 {
		t.Fatalf("merge error code=%d", code)
	}
	out.Reset()
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.json")
	if err := os.WriteFile(basePath, []byte(`{"openapi":"3.1.0","paths":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cliOpenAPIDial = func(string) (openAPIClient, io.Closer, error) {
		return &fakeOpenAPIClient{spec: []byte(`{"paths":{"/m":{}}}`)}, closeCloser{}, nil
	}
	if code := runOpenAPI([]string{"--base", basePath}, &out); code != 0 || !strings.Contains(out.String(), `"/m"`) {
		t.Fatalf("custom base code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := runOpenAPI([]string{"--base", filepath.Join(dir, "missing")}, &out); code != 1 {
		t.Fatalf("missing base file code=%d", code)
	}
	out.Reset()
	if code := run([]string{"openapi", "--help"}, &out); code != 0 {
		t.Fatalf("dispatcher code=%d", code)
	}
	// Cover the default dial function branches.
	oldServiceDial := serviceclientDial
	defer func() { serviceclientDial = oldServiceDial }()
	serviceclientDial = func(string) (*grpc.ClientConn, error) { return nil, errors.New("dial fail") }
	if _, _, err := defaultOpenAPIClient("x"); err == nil {
		t.Fatal("expected dial error")
	}
	conn, err := serviceclient.Dial("passthrough:///127.0.0.1:1")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	serviceclientDial = func(string) (*grpc.ClientConn, error) { return conn, nil }
	if _, closer, err := defaultOpenAPIClient("x"); err != nil || closer == nil {
		t.Fatalf("default dial success = %v", err)
	}
}
