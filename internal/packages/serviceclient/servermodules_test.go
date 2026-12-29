package serviceclient

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type fakeCoreNew struct {
	contracts.UnimplementedCoreServer
	backupReq   *contracts.BackupRequest
	backupIndex *contracts.GetBackupIndexResponse
	err         error
}

func (f *fakeCoreNew) GetBackupIndex(context.Context, *contracts.GetBackupIndexRequest) (*contracts.GetBackupIndexResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.backupIndex, nil
}
func (f *fakeCoreNew) Backup(req *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
	f.backupReq = req
	if f.err != nil {
		return f.err
	}
	_ = stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Metadata{Metadata: &contracts.BackupMetadata{Filename: "x.zip", Group: req.GetGroup()}}})
	return stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Data{Data: []byte("zip")}})
}
func (f *fakeCoreNew) ReportResourceDeletes(context.Context, *contracts.ReportResourceChangesRequest) (*contracts.ReportResourceChangesResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &contracts.ReportResourceChangesResponse{Recorded: 2}, nil
}

type fakeModulesServer struct {
	contracts.UnimplementedServerModulesServer
	err error
}

func (f *fakeModulesServer) InvokeRoute(context.Context, *contracts.InvokeRouteRequest) (*contracts.InvokeRouteResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &contracts.InvokeRouteResponse{Matched: true, Status: 201, Headers: map[string]string{"X": "1"}, Body: []byte("ok")}, nil
}
func (f *fakeModulesServer) GetOpenAPI(context.Context, *contracts.GetOpenAPIRequest) (*contracts.GetOpenAPIResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &contracts.GetOpenAPIResponse{Spec: []byte(`{"paths":{}}`)}, nil
}

func TestNewServiceMethods(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	now := timestamppb.New(time.Unix(1700000000, 0).UTC())
	coreFake := &fakeCoreNew{backupIndex: &contracts.GetBackupIndexResponse{Groups: []*contracts.BackupGroup{{Name: "uploads", Description: "d", Available: true, FileCount: 2, SizeBytes: 3, LastModified: now}}}}
	modFake := &fakeModulesServer{}
	contracts.RegisterCoreServer(srv, coreFake)
	contracts.RegisterServerModulesServer(srv, modFake)
	go func() { _ = srv.Serve(lis) }()
	defer func() { srv.Stop(); _ = lis.Close() }()
	conn, err := Dial("passthrough:///" + lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	client := New(conn)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	idx, err := client.GetBackupIndex(ctx)
	if err != nil || len(idx) != 1 || idx[0].Name != "uploads" || idx[0].FileCount != 2 || idx[0].LastModified.IsZero() {
		t.Fatalf("GetBackupIndex = %+v, %v", idx, err)
	}
	reader, err := client.BackupGroup(ctx, "uploads")
	if err != nil {
		t.Fatalf("BackupGroup: %v", err)
	}
	if coreFake.backupReq.GetGroup() != "uploads" || reader.Metadata().Group != "uploads" {
		t.Fatalf("backup group metadata = %+v", reader.Metadata())
	}
	buf := make([]byte, 3)
	if _, err := reader.Read(buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	_ = reader.Close()
	recorded, err := client.ReportResourceDeletes(ctx, "git", []string{"a"})
	if err != nil || recorded != 2 {
		t.Fatalf("ReportResourceDeletes = %d, %v", recorded, err)
	}
	route, err := client.InvokeModuleRoute(ctx, "POST", "/x", "a=1", []byte("b"))
	if err != nil || !route.Matched || route.Status != 201 || route.Headers["X"] != "1" || string(route.Body) != "ok" {
		t.Fatalf("InvokeModuleRoute = %+v, %v", route, err)
	}
	spec, err := client.GetModuleOpenAPI(ctx)
	if err != nil || string(spec) != `{"paths":{}}` {
		t.Fatalf("GetModuleOpenAPI = %q, %v", spec, err)
	}

	boom := errors.New("boom")
	coreFake.err = boom
	modFake.err = boom
	if _, err := client.GetBackupIndex(ctx); err == nil {
		t.Fatal("expected index error")
	}
	if _, err := client.BackupGroup(ctx, "uploads"); err == nil {
		t.Fatal("expected backup group error")
	}
	if _, err := client.ReportResourceDeletes(ctx, "git", []string{"a"}); err == nil {
		t.Fatal("expected delete error")
	}
	if _, err := client.InvokeModuleRoute(ctx, "GET", "/x", "", nil); err == nil {
		t.Fatal("expected invoke error")
	}
	if _, err := client.GetModuleOpenAPI(ctx); err == nil {
		t.Fatal("expected openapi error")
	}
}
