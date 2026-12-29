package admin

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func generateTestKey(t *testing.T) (ed25519.PrivateKey, ssh.Signer) {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(privateKey)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return privateKey, signer
}

func writePrivateKeyFile(t *testing.T, path string, privateKey ed25519.PrivateKey) {
	t.Helper()
	block, err := ssh.MarshalPrivateKey(privateKey, "")
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
}

type testSFTPServer struct {
	addr           string
	uploads        string
	keyPath        string
	knownHostsPath string
	clientKey      ssh.Signer
	listener       net.Listener
	config         *ssh.ServerConfig
	rejectSession  bool
	mu             sync.Mutex
	conns          map[net.Conn]struct{}
	wg             sync.WaitGroup
}

func startTestSFTPServer(t *testing.T) *testSFTPServer {
	t.Helper()
	uploads := t.TempDir()
	clientPrivate, clientSigner := generateTestKey(t)
	_, hostSigner := generateTestKey(t)
	tmp := t.TempDir()
	keyPath := filepath.Join(tmp, "client_key")
	knownHostsPath := filepath.Join(tmp, "known_hosts")
	writePrivateKeyFile(t, keyPath, clientPrivate)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := listener.Addr().String()
	line := knownhosts.Line([]string{knownhosts.Normalize(addr)}, hostSigner.PublicKey())
	if err := os.WriteFile(knownHostsPath, []byte(line+"\n"), 0o600); err != nil {
		t.Fatalf("write known_hosts: %v", err)
	}
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) == string(clientSigner.PublicKey().Marshal()) {
				return &ssh.Permissions{}, nil
			}
			return nil, errors.New("unauthorized")
		},
	}
	config.AddHostKey(hostSigner)
	server := &testSFTPServer{
		addr: addr, uploads: uploads, keyPath: keyPath, knownHostsPath: knownHostsPath,
		clientKey: clientSigner, listener: listener, config: config, conns: make(map[net.Conn]struct{}),
	}
	server.wg.Add(1)
	go server.acceptLoop()
	t.Cleanup(func() {
		_ = listener.Close()
		server.mu.Lock()
		for conn := range server.conns {
			_ = conn.Close()
		}
		server.mu.Unlock()
		server.wg.Wait()
	})
	return server
}

func (s *testSFTPServer) acceptLoop() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns[conn] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.handleConn(conn)
	}
}

func (s *testSFTPServer) handleConn(conn net.Conn) {
	defer s.wg.Done()
	defer func() {
		_ = conn.Close()
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
	}()
	sshConn, chans, reqs, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		return
	}
	defer func() { _ = sshConn.Close() }()
	go ssh.DiscardRequests(reqs)
	for newChannel := range chans {
		if s.rejectSession || newChannel.ChannelType() != "session" {
			_ = newChannel.Reject(ssh.UnknownChannelType, "rejected")
			continue
		}
		channel, requests, err := newChannel.Accept()
		if err != nil {
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handleSession(channel, requests)
		}()
	}
}

func (s *testSFTPServer) handleSession(channel ssh.Channel, requests <-chan *ssh.Request) {
	defer func() { _ = channel.Close() }()
	for request := range requests {
		var payload struct{ Name string }
		if request.Type == "subsystem" && ssh.Unmarshal(request.Payload, &payload) == nil && payload.Name == "sftp" {
			_ = request.Reply(true, nil)
			server, err := sftp.NewServer(channel)
			if err == nil {
				_ = server.Serve()
				_ = server.Close()
			}
			return
		}
		_ = request.Reply(false, nil)
	}
}

func (s *testSFTPServer) newBackend(t *testing.T) *SFTPBackend {
	t.Helper()
	backend, err := NewSFTPBackend(SFTPOptions{
		Addr: s.addr, User: "test", KeyPath: s.keyPath, KnownHostsPath: s.knownHostsPath,
		Root: s.uploads, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewSFTPBackend: %v", err)
	}
	return backend
}

func writeLocalFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

type testFileInfo struct {
	name    string
	size    int64
	mode    os.FileMode
	modTime time.Time
}

func (i testFileInfo) Name() string       { return i.name }
func (i testFileInfo) Size() int64        { return i.size }
func (i testFileInfo) Mode() os.FileMode  { return i.mode }
func (i testFileInfo) ModTime() time.Time { return i.modTime }
func (i testFileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i testFileInfo) Sys() any           { return nil }

type fakeSession struct {
	lstatFn         func(string) (os.FileInfo, error)
	statFn          func(string) (os.FileInfo, error)
	readDirFn       func(string) ([]os.FileInfo, error)
	readLinkFn      func(string) (string, error)
	openFn          func(string) (io.ReadCloser, error)
	createFn        func(string) (io.WriteCloser, error)
	mkdirFn         func(string) error
	removeFn        func(string) error
	removeDirFn     func(string) error
	renameFn        func(string, string) error
	posixRenameFn   func(string, string) error
	symlinkFn       func(string, string) error
	closeFn         func() error
	removeCalls     []string
	posixRenameSeen [][2]string
}

func (f *fakeSession) Lstat(p string) (os.FileInfo, error) {
	if f.lstatFn != nil {
		return f.lstatFn(p)
	}
	return nil, errors.New("unexpected Lstat")
}
func (f *fakeSession) Stat(p string) (os.FileInfo, error) {
	if f.statFn != nil {
		return f.statFn(p)
	}
	return nil, errors.New("unexpected Stat")
}
func (f *fakeSession) ReadDir(p string) ([]os.FileInfo, error) {
	if f.readDirFn != nil {
		return f.readDirFn(p)
	}
	return nil, errors.New("unexpected ReadDir")
}
func (f *fakeSession) ReadLink(p string) (string, error) {
	if f.readLinkFn != nil {
		return f.readLinkFn(p)
	}
	return "", errors.New("unexpected ReadLink")
}
func (f *fakeSession) Open(p string) (io.ReadCloser, error) {
	if f.openFn != nil {
		return f.openFn(p)
	}
	return nil, errors.New("unexpected Open")
}
func (f *fakeSession) Create(p string) (io.WriteCloser, error) {
	if f.createFn != nil {
		return f.createFn(p)
	}
	return nil, errors.New("unexpected Create")
}
func (f *fakeSession) Mkdir(p string) error {
	if f.mkdirFn != nil {
		return f.mkdirFn(p)
	}
	return errors.New("unexpected Mkdir")
}
func (f *fakeSession) Remove(p string) error {
	f.removeCalls = append(f.removeCalls, p)
	if f.removeFn != nil {
		return f.removeFn(p)
	}
	return nil
}
func (f *fakeSession) RemoveDirectory(p string) error {
	if f.removeDirFn != nil {
		return f.removeDirFn(p)
	}
	return nil
}
func (f *fakeSession) Rename(a, b string) error {
	if f.renameFn != nil {
		return f.renameFn(a, b)
	}
	return nil
}
func (f *fakeSession) PosixRename(a, b string) error {
	f.posixRenameSeen = append(f.posixRenameSeen, [2]string{a, b})
	if f.posixRenameFn != nil {
		return f.posixRenameFn(a, b)
	}
	return nil
}
func (f *fakeSession) Symlink(a, b string) error {
	if f.symlinkFn != nil {
		return f.symlinkFn(a, b)
	}
	return nil
}
func (f *fakeSession) Close() error {
	if f.closeFn != nil {
		return f.closeFn()
	}
	return nil
}

func fakeBackend(session sftpSession) *SFTPBackend {
	return &SFTPBackend{
		root:     "/root",
		timeout:  time.Second,
		now:      time.Now,
		inFlight: make(map[string]struct{}),
		dial: func(context.Context) (sftpSession, error) {
			return session, nil
		},
	}
}
