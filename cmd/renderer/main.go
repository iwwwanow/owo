package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/iwwwanow/owo/internal/config"
	"github.com/iwwwanow/owo/internal/contracts"
	"github.com/iwwwanow/owo/internal/domain"
	"github.com/iwwwanow/owo/internal/renderer"
	"github.com/iwwwanow/owo/internal/serviceclient"
	"google.golang.org/grpc"
)

const (
	defaultRendererListen = "127.0.0.1:9002"
	defaultCoreAddr       = "127.0.0.1:9001"
)

var (
	getenv          = os.Getenv
	logger          = slog.Default()
	exitFunc        = os.Exit
	notifyContext   = signal.NotifyContext
	listen          = net.Listen
	newGRPCServer   = grpc.NewServer
	dial            = serviceclient.Dial
	shutdownTimeout = 10 * time.Second
	gracefulStop    = func(s *grpc.Server) { s.GracefulStop() }
)

func main() {
	if err := run(); err != nil {
		logger.Error("owo renderer failed", "error", err)
		exitFunc(1)
	}
}

func run() error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	disabled, err := config.ParseDisabledFeatures(domain.ServiceRenderer, getenv(config.EnvDisabledFeatures))
	if err != nil {
		return err
	}
	coreAddr := getenv("CORE_ADDR")
	if coreAddr == "" {
		coreAddr = defaultCoreAddr
	}
	rendererAddr := getenv("RENDERER_LISTEN_ADDR")
	if rendererAddr == "" {
		rendererAddr = defaultRendererListen
	}

	coreConn, err := dial(coreAddr)
	if err != nil {
		return err
	}
	defer func() { _ = coreConn.Close() }()
	client := serviceclient.New(coreConn)

	htmlRenderer, err := renderer.New(cfg.TemplatesDir)
	if err != nil {
		return err
	}
	listener, err := listen("tcp", rendererAddr)
	if err != nil {
		return err
	}

	features := domain.Catalog(domain.ServiceRenderer)
	for i := range features {
		if disabled[features[i].ID] {
			features[i].Enabled = false
		}
	}
	registrar := serviceclient.NewRegistrar(serviceclient.RegistrarOptions{
		Registry: client.Registry,
		Service:  domain.ServiceRenderer,
		Features: features,
		Logger:   logger,
	})
	registrarCtx, cancelRegistrar := context.WithCancel(context.Background())
	registrarDone := make(chan struct{})
	go func() {
		defer close(registrarDone)
		registrar.Run(registrarCtx)
	}()
	defer func() {
		cancelRegistrar()
		<-registrarDone
	}()

	grpcServer := newGRPCServer()
	contracts.RegisterRendererServer(grpcServer, renderer.NewGRPCServer(htmlRenderer, client))
	logger.Info("renderer starting", "addr", rendererAddr)
	return serve(grpcServer, listener)
}

func serve(grpcServer *grpc.Server, listener net.Listener) error {
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- grpcServer.Serve(listener)
	}()

	ctx, stop := notifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serveErr:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return err
		}
		return nil

	case <-ctx.Done():
		stopped := make(chan struct{})
		stopFn := gracefulStop
		go func() {
			stopFn(grpcServer)
			close(stopped)
		}()
		timer := time.NewTimer(shutdownTimeout)
		defer timer.Stop()
		select {
		case <-stopped:
		case <-timer.C:
			grpcServer.Stop()
		}
		err := <-serveErr
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return err
		}
		return nil
	}
}
