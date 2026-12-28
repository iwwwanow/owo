package serviceclient

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type coreTestServer struct {
	contracts.UnimplementedCoreServer
	getPageData func(context.Context, *contracts.GetPageDataRequest) (*contracts.GetPageDataResponse, error)
	openUpload  func(*contracts.OpenUploadRequest, grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error
	backup      func(*contracts.BackupRequest, grpc.ServerStreamingServer[contracts.BackupResponse]) error
	clearCache  func(context.Context, *contracts.ClearCacheRequest) (*contracts.ClearCacheResponse, error)
	listSitemap func(context.Context, *contracts.ListSitemapEntriesRequest) (*contracts.ListSitemapEntriesResponse, error)
}

func (s *coreTestServer) GetPageData(ctx context.Context, req *contracts.GetPageDataRequest) (*contracts.GetPageDataResponse, error) {
	if s.getPageData != nil {
		return s.getPageData(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *coreTestServer) OpenUpload(req *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
	if s.openUpload != nil {
		return s.openUpload(req, stream)
	}
	return status.Error(codes.Unimplemented, "test")
}

func (s *coreTestServer) Backup(req *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
	if s.backup != nil {
		return s.backup(req, stream)
	}
	return status.Error(codes.Unimplemented, "test")
}

func (s *coreTestServer) ClearCache(ctx context.Context, req *contracts.ClearCacheRequest) (*contracts.ClearCacheResponse, error) {
	if s.clearCache != nil {
		return s.clearCache(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *coreTestServer) ListSitemapEntries(ctx context.Context, req *contracts.ListSitemapEntriesRequest) (*contracts.ListSitemapEntriesResponse, error) {
	if s.listSitemap != nil {
		return s.listSitemap(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

type rendererTestServer struct {
	contracts.UnimplementedRendererServer
	renderPage  func(context.Context, *contracts.RenderResourcePageRequest) (*contracts.RenderHTMLResponse, error)
	renderError func(context.Context, *contracts.RenderErrorPageRequest) (*contracts.RenderHTMLResponse, error)
	sitemap     func(context.Context, *contracts.RenderSitemapRequest) (*contracts.RenderTextResponse, error)
	robots      func(context.Context, *contracts.RenderRobotsRequest) (*contracts.RenderTextResponse, error)
}

func (s *rendererTestServer) RenderResourcePage(ctx context.Context, req *contracts.RenderResourcePageRequest) (*contracts.RenderHTMLResponse, error) {
	if s.renderPage != nil {
		return s.renderPage(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *rendererTestServer) RenderErrorPage(ctx context.Context, req *contracts.RenderErrorPageRequest) (*contracts.RenderHTMLResponse, error) {
	if s.renderError != nil {
		return s.renderError(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *rendererTestServer) RenderSitemap(ctx context.Context, req *contracts.RenderSitemapRequest) (*contracts.RenderTextResponse, error) {
	if s.sitemap != nil {
		return s.sitemap(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *rendererTestServer) RenderRobots(ctx context.Context, req *contracts.RenderRobotsRequest) (*contracts.RenderTextResponse, error) {
	if s.robots != nil {
		return s.robots(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

type registryTestServer struct {
	contracts.UnimplementedServiceRegistryServer
	register   func(context.Context, *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error)
	heartbeat  func(context.Context, *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error)
	unregister func(context.Context, *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error)
	list       func(context.Context, *contracts.ListFeaturesRequest) (*contracts.ListFeaturesResponse, error)
}

func (s *registryTestServer) RegisterService(ctx context.Context, req *contracts.RegisterServiceRequest) (*contracts.RegisterServiceResponse, error) {
	if s.register != nil {
		return s.register(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *registryTestServer) Heartbeat(ctx context.Context, req *contracts.HeartbeatRequest) (*contracts.HeartbeatResponse, error) {
	if s.heartbeat != nil {
		return s.heartbeat(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *registryTestServer) Unregister(ctx context.Context, req *contracts.UnregisterRequest) (*contracts.UnregisterResponse, error) {
	if s.unregister != nil {
		return s.unregister(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func (s *registryTestServer) ListFeatures(ctx context.Context, req *contracts.ListFeaturesRequest) (*contracts.ListFeaturesResponse, error) {
	if s.list != nil {
		return s.list(ctx, req)
	}
	return nil, status.Error(codes.Unimplemented, "test")
}

func startTestClient(t *testing.T, core *coreTestServer, renderer *rendererTestServer, registry *registryTestServer) *Client {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen error: %v", err)
	}
	srv := grpc.NewServer()
	if core != nil {
		contracts.RegisterCoreServer(srv, core)
	}
	if renderer != nil {
		contracts.RegisterRendererServer(srv, renderer)
	}
	if registry != nil {
		contracts.RegisterServiceRegistryServer(srv, registry)
	}
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = listener.Close()
	})
	conn, err := Dial("passthrough:///" + listener.Addr().String())
	if err != nil {
		t.Fatalf("Dial error: %v", err)
	}
	client := New(conn)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestClientFeatures(t *testing.T) {
	ctx := context.Background()
	registry := &registryTestServer{
		list: func(context.Context, *contracts.ListFeaturesRequest) (*contracts.ListFeaturesResponse, error) {
			return &contracts.ListFeaturesResponse{Features: []*contracts.FeatureStatus{
				{Id: domain.FeatureCorePages, State: contracts.FeatureState_FEATURE_STATE_ACTIVE, Service: domain.ServiceCore},
				{Id: domain.FeatureRendererPages, State: contracts.FeatureState_FEATURE_STATE_INACTIVE, Reason: domain.FeatureReasonDependencyInactive},
			}}, nil
		},
	}
	client := startTestClient(t, nil, nil, registry)
	statuses, err := client.ListFeatures(ctx)
	if err != nil {
		t.Fatalf("ListFeatures error: %v", err)
	}
	if len(statuses) != 2 || statuses[0].State != domain.FeatureStateActive ||
		statuses[1].State != domain.FeatureStateInactive {
		t.Errorf("statuses = %+v", statuses)
	}
	found, ok, err := client.FeatureStatus(ctx, domain.FeatureCorePages)
	if err != nil || !ok || found.State != domain.FeatureStateActive {
		t.Errorf("FeatureStatus found = %+v %v %v", found, ok, err)
	}
	if _, ok, err := client.FeatureStatus(ctx, "missing"); err != nil || ok {
		t.Errorf("FeatureStatus missing ok=%v err=%v", ok, err)
	}

	down := startTestClient(t, nil, nil, &registryTestServer{
		list: func(context.Context, *contracts.ListFeaturesRequest) (*contracts.ListFeaturesResponse, error) {
			return nil, status.Error(codes.Unavailable, "down")
		},
	})
	if _, err := down.ListFeatures(ctx); err == nil {
		t.Fatal("ListFeatures expected error")
	}
	if _, _, err := down.FeatureStatus(ctx, domain.FeatureCorePages); err == nil {
		t.Fatal("FeatureStatus expected error")
	}
}

func TestClientGetPageData(t *testing.T) {
	ctx := context.Background()
	page := domain.PageData{
		Header:    domain.Header{Title: "req"},
		Page:      domain.Page{Title: "Page"},
		Resource:  domain.PageResource{Type: "text", Path: "plain.txt", Name: "plain.txt", Kind: "text"},
		Resources: []domain.ChildResource{{ID: "card-a", Path: "a", Title: "A"}},
	}
	client := startTestClient(t, &coreTestServer{
		getPageData: func(_ context.Context, req *contracts.GetPageDataRequest) (*contracts.GetPageDataResponse, error) {
			got := PageDataToProto(page)
			got.Header.Title = req.GetHost() + "|" + req.GetPath()
			return &contracts.GetPageDataResponse{Page: got}, nil
		},
	}, nil, nil)
	got, err := client.GetPageData(ctx, "plain.txt", "host")
	if err != nil {
		t.Fatalf("GetPageData error: %v", err)
	}
	if got.Header.Title != "host|plain.txt" || got.Page.Title != "Page" ||
		got.Resource.Path != "plain.txt" || len(got.Resources) != 1 {
		t.Errorf("GetPageData = %+v", got)
	}

	failing := startTestClient(t, &coreTestServer{
		getPageData: func(context.Context, *contracts.GetPageDataRequest) (*contracts.GetPageDataResponse, error) {
			return nil, status.Error(codes.NotFound, "missing")
		},
	}, nil, nil)
	if _, err := failing.GetPageData(ctx, "x", "host"); err == nil {
		t.Fatal("GetPageData expected error")
	}
}

func TestClientOpenUpload(t *testing.T) {
	ctx := context.Background()
	mod := time.Unix(12345, 0).UTC()

	t.Run("success", func(t *testing.T) {
		reqCh := make(chan *contracts.OpenUploadRequest, 1)
		client := startTestClient(t, &coreTestServer{
			openUpload: func(req *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
				reqCh <- req
				if err := stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Metadata{
					Metadata: &contracts.UploadMetadata{
						Size: 4, ModTime: timestamppb.New(mod), ContentType: "image/png",
						Filename: "a.png", Resized: true,
					},
				}}); err != nil {
					return err
				}
				if err := stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Data{Data: []byte("ab")}}); err != nil {
					return err
				}
				return stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Data{Data: []byte("cd")}})
			},
		}, nil, nil)
		reader, err := client.OpenUpload(ctx, OpenUploadRequest{
			Path: "a.png", Offset: 1, Length: 2, Resize: true, Width: 10, Height: 20,
		})
		if err != nil {
			t.Fatalf("OpenUpload error: %v", err)
		}
		req := <-reqCh
		if req.GetPath() != "a.png" || req.GetOffset() != 1 || req.GetLength() != 2 ||
			!req.GetResize() || req.GetWidth() != 10 || req.GetHeight() != 20 {
			t.Errorf("request = %+v", req)
		}
		meta := reader.Metadata()
		if meta.Size != 4 || meta.ContentType != "image/png" || meta.Filename != "a.png" ||
			!meta.Resized || !meta.ModTime.Equal(mod) {
			t.Errorf("metadata = %+v", meta)
		}
		var data []byte
		buf := make([]byte, 1)
		for {
			n, err := reader.Read(buf)
			if n > 0 {
				data = append(data, buf[:n]...)
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("Read error: %v", err)
			}
		}
		if string(data) != "abcd" {
			t.Errorf("data = %q", data)
		}
		if _, err := reader.Read(buf); !errors.Is(err, io.EOF) {
			t.Errorf("read after EOF err = %v", err)
		}
		if err := reader.Close(); err != nil {
			t.Errorf("Close error: %v", err)
		}
	})

	t.Run("metadata without modtime and empty data chunk", func(t *testing.T) {
		client := startTestClient(t, &coreTestServer{
			openUpload: func(_ *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
				if err := stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Metadata{
					Metadata: &contracts.UploadMetadata{Size: 1, Filename: "x"},
				}}); err != nil {
					return err
				}
				if err := stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Data{Data: nil}}); err != nil {
					return err
				}
				return stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Data{Data: []byte("x")}})
			},
		}, nil, nil)
		reader, err := client.OpenUpload(ctx, OpenUploadRequest{Path: "x"})
		if err != nil {
			t.Fatalf("OpenUpload error: %v", err)
		}
		if !reader.Metadata().ModTime.IsZero() {
			t.Errorf("modtime = %v, want zero", reader.Metadata().ModTime)
		}
		data, err := io.ReadAll(reader)
		if err != nil || string(data) != "x" {
			t.Errorf("ReadAll = %q %v", data, err)
		}
	})

	t.Run("errors", func(t *testing.T) {
		firstMessageData := startTestClient(t, &coreTestServer{
			openUpload: func(_ *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
				return stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Data{Data: []byte("x")}})
			},
		}, nil, nil)
		if _, err := firstMessageData.OpenUpload(ctx, OpenUploadRequest{}); err == nil {
			t.Fatal("expected metadata error")
		}

		firstRecvError := startTestClient(t, &coreTestServer{
			openUpload: func(*contracts.OpenUploadRequest, grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
				return status.Error(codes.Internal, "boom")
			},
		}, nil, nil)
		if _, err := firstRecvError.OpenUpload(ctx, OpenUploadRequest{}); err == nil {
			t.Fatal("expected first Recv error")
		}

		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := firstMessageData.OpenUpload(canceled, OpenUploadRequest{}); err == nil {
			t.Fatal("expected stream open error on canceled context")
		}

		wrongAfterMeta := startTestClient(t, &coreTestServer{
			openUpload: func(_ *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
				if err := stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Metadata{
					Metadata: &contracts.UploadMetadata{},
				}}); err != nil {
					return err
				}
				return stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Metadata{
					Metadata: &contracts.UploadMetadata{},
				}})
			},
		}, nil, nil)
		reader, err := wrongAfterMeta.OpenUpload(ctx, OpenUploadRequest{})
		if err != nil {
			t.Fatalf("OpenUpload error: %v", err)
		}
		if _, err := reader.Read(make([]byte, 1)); err == nil {
			t.Fatal("expected unexpected message error")
		}

		streamError := startTestClient(t, &coreTestServer{
			openUpload: func(_ *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
				if err := stream.Send(&contracts.OpenUploadResponse{Kind: &contracts.OpenUploadResponse_Metadata{
					Metadata: &contracts.UploadMetadata{Size: 5},
				}}); err != nil {
					return err
				}
				return status.Error(codes.Internal, "stream failed")
			},
		}, nil, nil)
		reader, err = streamError.OpenUpload(ctx, OpenUploadRequest{})
		if err != nil {
			t.Fatalf("OpenUpload error: %v", err)
		}
		if _, err := reader.Read(make([]byte, 1)); err == nil {
			t.Fatal("expected stream read error")
		}
	})
}

func TestClientBackup(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		client := startTestClient(t, &coreTestServer{
			backup: func(_ *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
				if err := stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Metadata{
					Metadata: &contracts.BackupMetadata{Filename: "owo.zip"},
				}}); err != nil {
					return err
				}
				if err := stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Data{Data: []byte("ab")}}); err != nil {
					return err
				}
				return stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Data{Data: []byte("cd")}})
			},
		}, nil, nil)
		reader, err := client.Backup(ctx)
		if err != nil {
			t.Fatalf("Backup error: %v", err)
		}
		if reader.Metadata().Filename != "owo.zip" {
			t.Errorf("metadata = %+v", reader.Metadata())
		}
		var data []byte
		buf := make([]byte, 1)
		for {
			n, err := reader.Read(buf)
			if n > 0 {
				data = append(data, buf[:n]...)
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("Read error: %v", err)
			}
		}
		if string(data) != "abcd" {
			t.Errorf("data = %q", data)
		}
		if _, err := reader.Read(buf); !errors.Is(err, io.EOF) {
			t.Errorf("read after EOF err = %v", err)
		}
		if err := reader.Close(); err != nil {
			t.Errorf("Close error: %v", err)
		}
	})

	t.Run("errors", func(t *testing.T) {
		firstMessageData := startTestClient(t, &coreTestServer{
			backup: func(_ *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
				return stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Data{Data: []byte("x")}})
			},
		}, nil, nil)
		if _, err := firstMessageData.Backup(ctx); err == nil {
			t.Fatal("expected metadata error")
		}

		firstRecvError := startTestClient(t, &coreTestServer{
			backup: func(*contracts.BackupRequest, grpc.ServerStreamingServer[contracts.BackupResponse]) error {
				return status.Error(codes.Internal, "boom")
			},
		}, nil, nil)
		if _, err := firstRecvError.Backup(ctx); err == nil {
			t.Fatal("expected first Recv error")
		}

		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := firstMessageData.Backup(canceled); err == nil {
			t.Fatal("expected stream open error on canceled context")
		}

		wrongAfterMeta := startTestClient(t, &coreTestServer{
			backup: func(_ *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
				if err := stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Metadata{
					Metadata: &contracts.BackupMetadata{},
				}}); err != nil {
					return err
				}
				return stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Metadata{
					Metadata: &contracts.BackupMetadata{},
				}})
			},
		}, nil, nil)
		reader, err := wrongAfterMeta.Backup(ctx)
		if err != nil {
			t.Fatalf("Backup error: %v", err)
		}
		if _, err := reader.Read(make([]byte, 1)); err == nil {
			t.Fatal("expected unexpected message error")
		}

		streamError := startTestClient(t, &coreTestServer{
			backup: func(_ *contracts.BackupRequest, stream grpc.ServerStreamingServer[contracts.BackupResponse]) error {
				if err := stream.Send(&contracts.BackupResponse{Kind: &contracts.BackupResponse_Metadata{
					Metadata: &contracts.BackupMetadata{Filename: "x"},
				}}); err != nil {
					return err
				}
				return status.Error(codes.Internal, "stream failed")
			},
		}, nil, nil)
		reader, err = streamError.Backup(ctx)
		if err != nil {
			t.Fatalf("Backup error: %v", err)
		}
		if _, err := reader.Read(make([]byte, 1)); err == nil {
			t.Fatal("expected stream read error")
		}
	})
}

func TestClientClearCacheAndSitemap(t *testing.T) {
	ctx := context.Background()
	mod := time.Unix(123, 0).UTC()
	client := startTestClient(t, &coreTestServer{
		clearCache: func(context.Context, *contracts.ClearCacheRequest) (*contracts.ClearCacheResponse, error) {
			return &contracts.ClearCacheResponse{}, nil
		},
		listSitemap: func(context.Context, *contracts.ListSitemapEntriesRequest) (*contracts.ListSitemapEntriesResponse, error) {
			return &contracts.ListSitemapEntriesResponse{Entries: []*contracts.SitemapEntry{
				{Path: "", LastMod: timestamppb.New(mod)},
				{Path: "plain.txt"},
			}}, nil
		},
	}, nil, nil)
	if err := client.ClearCache(ctx); err != nil {
		t.Fatalf("ClearCache error: %v", err)
	}
	entries, err := client.ListSitemapEntries(ctx)
	if err != nil {
		t.Fatalf("ListSitemapEntries error: %v", err)
	}
	if len(entries) != 2 || entries[0].Path != "" || !entries[0].LastMod.Equal(mod) ||
		entries[1].Path != "plain.txt" || !entries[1].LastMod.IsZero() {
		t.Errorf("entries = %+v", entries)
	}

	erroring := startTestClient(t, &coreTestServer{
		clearCache: func(context.Context, *contracts.ClearCacheRequest) (*contracts.ClearCacheResponse, error) {
			return nil, status.Error(codes.Internal, "clear failed")
		},
		listSitemap: func(context.Context, *contracts.ListSitemapEntriesRequest) (*contracts.ListSitemapEntriesResponse, error) {
			return nil, status.Error(codes.Internal, "sitemap failed")
		},
	}, nil, nil)
	if err := erroring.ClearCache(ctx); err == nil {
		t.Fatal("ClearCache expected error")
	}
	if _, err := erroring.ListSitemapEntries(ctx); err == nil {
		t.Fatal("ListSitemapEntries expected error")
	}
}

func TestClientRenderer(t *testing.T) {
	ctx := context.Background()
	page := domain.PageData{
		Header:   domain.Header{Title: "host"},
		Page:     domain.Page{Title: "Page"},
		Resource: domain.PageResource{Type: "html", Path: "page", Name: "page", Kind: "directory", MarkdownLoaded: true},
	}

	t.Run("resource page", func(t *testing.T) {
		reqCh := make(chan *contracts.RenderResourcePageRequest, 1)
		client := startTestClient(t, nil, &rendererTestServer{
			renderPage: func(_ context.Context, req *contracts.RenderResourcePageRequest) (*contracts.RenderHTMLResponse, error) {
				reqCh <- req
				return &contracts.RenderHTMLResponse{Html: "<h1>" + req.GetHost() + "</h1>"}, nil
			},
		}, nil)
		html, err := client.RenderResourcePage(ctx, page, "host", "https://base")
		if err != nil {
			t.Fatalf("RenderResourcePage error: %v", err)
		}
		if html != "<h1>host</h1>" {
			t.Errorf("html = %q", html)
		}
		req := <-reqCh
		if req.GetHost() != "host" || req.GetBaseUrl() != "https://base" ||
			req.GetPage().GetResource().GetPath() != "page" ||
			!req.GetPage().GetResource().GetMarkdownLoaded() {
			t.Errorf("request = %+v", req)
		}
		failing := startTestClient(t, nil, &rendererTestServer{
			renderPage: func(context.Context, *contracts.RenderResourcePageRequest) (*contracts.RenderHTMLResponse, error) {
				return nil, status.Error(codes.Internal, "render failed")
			},
		}, nil)
		if _, err := failing.RenderResourcePage(ctx, page, "host", ""); err == nil {
			t.Fatal("RenderResourcePage expected error")
		}
	})

	t.Run("error page", func(t *testing.T) {
		reqCh := make(chan *contracts.RenderErrorPageRequest, 1)
		client := startTestClient(t, nil, &rendererTestServer{
			renderError: func(_ context.Context, req *contracts.RenderErrorPageRequest) (*contracts.RenderHTMLResponse, error) {
				reqCh <- req
				return &contracts.RenderHTMLResponse{Html: "error"}, nil
			},
		}, nil)
		html, err := client.RenderErrorPage(ctx, 404, "404 Not Found", "Page not found.", "/missing", "host", "https://base")
		if err != nil || html != "error" {
			t.Fatalf("RenderErrorPage = %q %v", html, err)
		}
		req := <-reqCh
		if req.GetStatusCode() != 404 || req.GetStatusText() != "404 Not Found" ||
			req.GetMessage() != "Page not found." || req.GetPath() != "/missing" ||
			req.GetHost() != "host" || req.GetBaseUrl() != "https://base" {
			t.Errorf("request = %+v", req)
		}
		failing := startTestClient(t, nil, &rendererTestServer{
			renderError: func(context.Context, *contracts.RenderErrorPageRequest) (*contracts.RenderHTMLResponse, error) {
				return nil, status.Error(codes.Internal, "error render failed")
			},
		}, nil)
		if _, err := failing.RenderErrorPage(ctx, 500, "500", "msg", "/", "host", ""); err == nil {
			t.Fatal("RenderErrorPage expected error")
		}
	})

	t.Run("sitemap", func(t *testing.T) {
		reqCh := make(chan *contracts.RenderSitemapRequest, 1)
		client := startTestClient(t, nil, &rendererTestServer{
			sitemap: func(_ context.Context, req *contracts.RenderSitemapRequest) (*contracts.RenderTextResponse, error) {
				reqCh <- req
				return &contracts.RenderTextResponse{Body: "<urlset/>"}, nil
			},
		}, nil)
		mod := time.Unix(123, 0).UTC()
		body, err := client.RenderSitemap(ctx, []domain.SitemapEntry{
			{Path: "", LastMod: mod},
			{Path: "item.txt"},
		}, "https://base")
		if err != nil || body != "<urlset/>" {
			t.Fatalf("RenderSitemap = %q %v", body, err)
		}
		req := <-reqCh
		if req.GetBaseUrl() != "https://base" || len(req.GetEntries()) != 2 ||
			req.GetEntries()[0].GetLastMod() == nil || req.GetEntries()[1].GetLastMod() != nil {
			t.Errorf("request = %+v", req)
		}
		failing := startTestClient(t, nil, &rendererTestServer{
			sitemap: func(context.Context, *contracts.RenderSitemapRequest) (*contracts.RenderTextResponse, error) {
				return nil, status.Error(codes.Internal, "sitemap failed")
			},
		}, nil)
		if _, err := failing.RenderSitemap(ctx, nil, "https://base"); err == nil {
			t.Fatal("RenderSitemap expected error")
		}
	})

	t.Run("robots", func(t *testing.T) {
		reqCh := make(chan *contracts.RenderRobotsRequest, 1)
		client := startTestClient(t, nil, &rendererTestServer{
			robots: func(_ context.Context, req *contracts.RenderRobotsRequest) (*contracts.RenderTextResponse, error) {
				reqCh <- req
				return &contracts.RenderTextResponse{Body: "robots"}, nil
			},
		}, nil)
		body, err := client.RenderRobots(ctx, "https://base")
		if err != nil || body != "robots" {
			t.Fatalf("RenderRobots = %q %v", body, err)
		}
		if req := <-reqCh; req.GetBaseUrl() != "https://base" {
			t.Errorf("request = %+v", req)
		}
		failing := startTestClient(t, nil, &rendererTestServer{
			robots: func(context.Context, *contracts.RenderRobotsRequest) (*contracts.RenderTextResponse, error) {
				return nil, status.Error(codes.Internal, "robots failed")
			},
		}, nil)
		if _, err := failing.RenderRobots(ctx, "https://base"); err == nil {
			t.Fatal("RenderRobots expected error")
		}
	})
}
