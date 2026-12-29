package registry

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func startGRPCTestServer(t *testing.T, reg *Registry) contracts.ServiceRegistryClient {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen error: %v", err)
	}
	server := grpc.NewServer()
	contracts.RegisterServiceRegistryServer(server, NewGRPCServer(reg))
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	conn, err := grpc.NewClient(
		"passthrough:///"+listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient error: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return contracts.NewServiceRegistryClient(conn)
}

func TestGRPCServiceRegistry(t *testing.T) {
	clock := newFakeClock()
	reg := New(Options{LeaseTTL: time.Minute, Clock: clock.Now})
	client := startGRPCTestServer(t, reg)
	ctx := context.Background()

	registerResp, err := client.RegisterService(ctx, &contracts.RegisterServiceRequest{
		Service:    domain.ServiceRenderer,
		InstanceId: "r1",
		Features: []*contracts.Feature{
			{
				Id:              domain.FeatureRendererPages,
				ContractVersion: domain.FeatureContractVersion,
				Requires: []*contracts.FeatureRequirement{{
					Id:              domain.FeatureCorePages,
					ContractVersion: domain.FeatureContractVersion,
				}},
				Enabled: true,
			},
			{
				Id:              domain.FeatureRendererRobots,
				ContractVersion: domain.FeatureContractVersion,
				Enabled:         false,
			},
		},
	})
	if err != nil {
		t.Fatalf("RegisterService error: %v", err)
	}
	if got := registerResp.GetLeaseTtl().AsDuration(); got != time.Minute {
		t.Errorf("lease_ttl = %v, want 1m", got)
	}
	statuses := registerResp.GetFeatures()
	if len(statuses) != 13 {
		t.Fatalf("register response feature count = %d, want 13", len(statuses))
	}
	pages := protoStatusByID(t, statuses, domain.FeatureRendererPages)
	if pages.GetState() != contracts.FeatureState_FEATURE_STATE_ACTIVE || pages.GetReason() != "" || pages.GetService() != domain.ServiceRenderer {
		t.Errorf("renderer.pages proto status = %+v", pages)
	}
	if len(pages.GetRequires()) != 1 || pages.GetRequires()[0].GetId() != domain.FeatureCorePages ||
		pages.GetRequires()[0].GetContractVersion() != domain.FeatureContractVersion {
		t.Errorf("renderer.pages requires = %+v", pages.GetRequires())
	}
	robots := protoStatusByID(t, statuses, domain.FeatureRendererRobots)
	if robots.GetState() != contracts.FeatureState_FEATURE_STATE_INACTIVE ||
		robots.GetReason() != domain.FeatureReasonDisabled || robots.GetEnabled() {
		t.Errorf("renderer.robots proto status = %+v", robots)
	}

	heartbeatResp, err := client.Heartbeat(ctx, &contracts.HeartbeatRequest{
		Service:    domain.ServiceRenderer,
		InstanceId: "r1",
	})
	if err != nil {
		t.Fatalf("Heartbeat error: %v", err)
	}
	if got := heartbeatResp.GetLeaseTtl().AsDuration(); got != time.Minute {
		t.Errorf("heartbeat lease_ttl = %v, want 1m", got)
	}

	listResp, err := client.ListFeatures(ctx, &contracts.ListFeaturesRequest{})
	if err != nil {
		t.Fatalf("ListFeatures error: %v", err)
	}
	if len(listResp.GetFeatures()) != 13 {
		t.Fatalf("ListFeatures count = %d, want 13", len(listResp.GetFeatures()))
	}

	_, err = client.RegisterService(ctx, &contracts.RegisterServiceRequest{
		Service:    "other",
		InstanceId: "o1",
		Features: []*contracts.Feature{{
			Id:              domain.FeatureRendererPages,
			ContractVersion: domain.FeatureContractVersion,
			Enabled:         true,
		}},
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Errorf("duplicate feature code = %v, want AlreadyExists (%v)", status.Code(err), err)
	}

	_, err = client.RegisterService(ctx, &contracts.RegisterServiceRequest{
		Service:    "dup",
		InstanceId: "d1",
		Features: []*contracts.Feature{
			{Id: "dup.feature", ContractVersion: 1, Enabled: true},
			{Id: "dup.feature", ContractVersion: 1, Enabled: true},
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("duplicate in request code = %v, want InvalidArgument (%v)", status.Code(err), err)
	}

	_, err = client.RegisterService(ctx, &contracts.RegisterServiceRequest{
		InstanceId: "missing-service",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("empty service code = %v, want InvalidArgument (%v)", status.Code(err), err)
	}

	_, err = client.Heartbeat(ctx, &contracts.HeartbeatRequest{
		Service:    "missing",
		InstanceId: "m1",
	})
	if status.Code(err) != codes.NotFound {
		t.Errorf("unknown heartbeat code = %v, want NotFound (%v)", status.Code(err), err)
	}

	_, err = client.Unregister(ctx, &contracts.UnregisterRequest{
		InstanceId: "missing-service",
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("unregister validation code = %v, want InvalidArgument (%v)", status.Code(err), err)
	}

	unregisterResp, err := client.Unregister(ctx, &contracts.UnregisterRequest{
		Service:    domain.ServiceRenderer,
		InstanceId: "r1",
	})
	if err != nil || unregisterResp == nil {
		t.Fatalf("Unregister response = %v, %v", unregisterResp, err)
	}
	if _, err := client.Heartbeat(ctx, &contracts.HeartbeatRequest{
		Service:    domain.ServiceRenderer,
		InstanceId: "r1",
	}); status.Code(err) != codes.NotFound {
		t.Errorf("heartbeat after unregister code = %v, want NotFound (%v)", status.Code(err), err)
	}
}

func TestToGRPCErrorInternalFallback(t *testing.T) {
	err := toGRPCError(errors.New("boom"))
	if status.Code(err) != codes.Internal {
		t.Errorf("toGRPCError code = %v, want Internal", status.Code(err))
	}
}

func TestStateToProtoInactive(t *testing.T) {
	if got := stateToProto(domain.FeatureStateInactive); got != contracts.FeatureState_FEATURE_STATE_INACTIVE {
		t.Errorf("stateToProto(inactive) = %v", got)
	}
}

func protoStatusByID(t *testing.T, statuses []*contracts.FeatureStatus, id string) *contracts.FeatureStatus {
	t.Helper()
	for _, st := range statuses {
		if st.GetId() == id {
			return st
		}
	}
	t.Fatalf("proto status %q not found", id)
	return nil
}
