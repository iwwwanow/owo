package gateway

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/serviceclient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadline time.Time
	err      error
	called   bool
}

func (d *deadlineRecorder) SetWriteDeadline(deadline time.Time) error {
	d.called = true
	d.deadline = deadline
	return d.err
}

type failWriter struct {
	header http.Header
}

func (f failWriter) Header() http.Header {
	if f.header == nil {
		return http.Header{}
	}
	return f.header
}

func (f failWriter) WriteHeader(int) {}

func (f failWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func authorizedRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.Header.Set("Authorization", "Bearer "+testAdminToken)
	return req
}

func TestGatewayAdminRoutesDisabledWithoutToken(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	stack.server.adminToken = ""
	process := stack.server.Handler()

	paths := []string{"/backup", "/cache/clear"}
	methods := []string{http.MethodGet, http.MethodPost, http.MethodHead, http.MethodPut}
	for _, path := range paths {
		for _, method := range methods {
			t.Run(method+" "+path, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(method, path, nil)
				req.Header.Set("Authorization", "Bearer "+testAdminToken)
				process.ServeHTTP(rec, req)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404", rec.Code)
				}
				if allow := rec.Header().Get("Allow"); allow != "" {
					t.Errorf("Allow = %q, want empty", allow)
				}
			})
		}
	}
}

func TestGatewayAdminRoutesMethodNotAllowed(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()

	cases := []struct {
		method string
		path   string
		allow  string
	}{
		{http.MethodPost, "/backup", http.MethodGet},
		{http.MethodHead, "/backup", http.MethodGet},
		{http.MethodPut, "/backup", http.MethodGet},
		{http.MethodGet, "/cache/clear", http.MethodPost},
		{http.MethodHead, "/cache/clear", http.MethodPost},
		{http.MethodDelete, "/cache/clear", http.MethodPost},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want 405", rec.Code)
			}
			if allow := rec.Header().Get("Allow"); allow != tc.allow {
				t.Errorf("Allow = %q, want %q", allow, tc.allow)
			}
		})
	}
}

func TestGatewayAdminRoutesUnauthorized(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()

	cases := []struct {
		name   string
		method string
		path   string
		header string
	}{
		{"missing header backup", http.MethodGet, "/backup", ""},
		{"wrong scheme backup", http.MethodGet, "/backup", "Basic dXNlcjpwYXNz"},
		{"wrong token backup", http.MethodGet, "/backup", "Bearer wrong-token"},
		{"missing header cache", http.MethodPost, "/cache/clear", ""},
		{"wrong token cache", http.MethodPost, "/cache/clear", "Bearer wrong-token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", got)
			}
		})
	}
}

func TestGatewayBackup(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	process := stack.server.Handler()

	rec := httptest.NewRecorder()
	process.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
	if rec.Code != http.StatusOK {
		t.Fatalf("backup index status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("backup index Content-Type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), `"groups"`) || !strings.Contains(rec.Body.String(), `"uploads"`) {
		t.Errorf("backup index body = %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	process.ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup/uploads"))
	if rec.Code != http.StatusOK {
		t.Fatalf("backup status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Errorf("backup Content-Type = %q", ct)
	}
	disposition := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, `attachment; filename="owo-backup-`) || !strings.HasSuffix(disposition, `.zip"`) {
		t.Errorf("backup Content-Disposition = %q", disposition)
	}
	data := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip.NewReader: %v", err)
	}
	found := false
	for _, f := range zr.File {
		if f.Name == "uploads/plain.txt" {
			found = true
		}
	}
	if !found {
		t.Error("backup zip missing uploads/plain.txt")
	}

	t.Run("too large", func(t *testing.T) {
		limited := newTestStack(t, stackOptions{backupMaxBytes: 1})
		rec := httptest.NewRecorder()
		limited.server.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup/uploads"))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "backup exceeds maximum size") {
			t.Errorf("body = %q", rec.Body.String())
		}
	})

	t.Run("too many files", func(t *testing.T) {
		limited := newTestStack(t, stackOptions{backupMaxFiles: 1})
		rec := httptest.NewRecorder()
		limited.server.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup/uploads"))
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "backup exceeds maximum file count") {
			t.Errorf("body = %q", rec.Body.String())
		}
	})

	t.Run("write deadline extended", func(t *testing.T) {
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
		before := time.Now()
		stack.server.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup/uploads", nil))
		after := time.Now()
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		if !rec.called {
			t.Fatal("SetWriteDeadline not called")
		}
		wantMin := before.Add(backupWriteTimeout - time.Second)
		wantMax := after.Add(backupWriteTimeout + time.Second)
		if rec.deadline.Before(wantMin) || rec.deadline.After(wantMax) {
			t.Errorf("deadline = %v", rec.deadline)
		}
	})

	t.Run("write deadline error logged", func(t *testing.T) {
		rec := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder(), err: errors.New("deadline failed")}
		stack.server.handleBackup(rec, httptest.NewRequest(http.MethodGet, "/backup/uploads", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("write error after headers logged", func(t *testing.T) {
		stack.server.handleBackup(failWriter{header: http.Header{}}, httptest.NewRequest(http.MethodGet, "/backup/uploads", nil))
	})
}

func TestGatewayBackupErrors(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"failed precondition", status.Error(codes.FailedPrecondition, "inactive"), http.StatusNotFound, "404 page not found"},
		{"already exists", status.Error(codes.AlreadyExists, "running"), http.StatusTooManyRequests, "Too Many Requests"},
		{"out of range", status.Error(codes.OutOfRange, "backup exceeds maximum size"), http.StatusRequestEntityTooLarge, "backup exceeds maximum size"},
		{"internal", status.Error(codes.Internal, "backup failed"), http.StatusInternalServerError, "backup failed"},
		{"unknown", errors.New("plain failure"), http.StatusInternalServerError, "backup failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			coreClient := &fakeCore{backup: func(context.Context) (*serviceclient.BackupReader, error) {
				return nil, tc.err
			}}
			s := newFakeGateway(nil, coreClient, nil)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup/uploads"))
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", rec.Code, tc.wantCode, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Errorf("body = %q, want contains %q", rec.Body.String(), tc.wantBody)
			}
		})
	}

	t.Run("stream error after metadata", func(t *testing.T) {
		fake := &fakeGRPCCore{backup: func(stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
			if err := stream.Send(&contracts.BackupResponse{
				Kind: &contracts.BackupResponse_Metadata{
					Metadata: &contracts.BackupMetadata{Filename: "backup.zip"},
				},
			}); err != nil {
				return err
			}
			if err := stream.Send(&contracts.BackupResponse{
				Kind: &contracts.BackupResponse_Data{Data: []byte("chunk")},
			}); err != nil {
				return err
			}
			return status.Error(codes.Internal, "stream failed")
		}}
		client := startFakeCoreGRPC(t, fake)
		s := newFakeGateway(nil, client, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup/uploads"))
		if rec.Code != http.StatusOK || rec.Body.String() != "chunk" {
			t.Fatalf("status = %d body = %q", rec.Code, rec.Body.String())
		}
	})
}

func TestGatewayCacheClear(t *testing.T) {
	stack := newTestStack(t, stackOptions{})
	writeTestFile(t, filepath.Join(stack.cache, "10x10", "photo.png"), "cached")

	rec := httptest.NewRecorder()
	stack.server.Handler().ServeHTTP(rec, authorizedRequest(http.MethodPost, "/cache/clear"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("cache clear status = %d", rec.Code)
	}
	entries, err := os.ReadDir(stack.cache)
	if err != nil {
		t.Fatalf("cache dir missing: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("cache dir not empty: %v", entries)
	}

	t.Run("failed precondition", func(t *testing.T) {
		coreClient := &fakeCore{clearCache: func(context.Context) error {
			return status.Error(codes.FailedPrecondition, "inactive")
		}}
		s := newFakeGateway(nil, coreClient, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodPost, "/cache/clear"))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		coreClient := &fakeCore{clearCache: func(context.Context) error {
			return status.Error(codes.Internal, "cache clear failed")
		}}
		s := newFakeGateway(nil, coreClient, nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodPost, "/cache/clear"))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "cache clear failed") {
			t.Errorf("body = %q", rec.Body.String())
		}
	})
}

func TestGatewayStatusMessage(t *testing.T) {
	if got := statusMessage(status.Error(codes.Internal, "message")); got != "message" {
		t.Errorf("statusMessage = %q", got)
	}
	if got := statusMessage(errors.New("plain")); got != "plain" {
		t.Errorf("statusMessage plain = %q", got)
	}
	empty := status.New(codes.Internal, "")
	if got := statusMessage(empty.Err()); !strings.Contains(got, "Internal") {
		t.Errorf("statusMessage empty = %q", got)
	}
}
