package admin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const (
	defaultSFTPTimeout = 15 * time.Second
	sftpCopyBufferSize = 32 * 1024
)

var randRead = rand.Read

type sftpSession interface {
	Lstat(string) (os.FileInfo, error)
	Stat(string) (os.FileInfo, error)
	ReadDir(string) ([]os.FileInfo, error)
	ReadLink(string) (string, error)
	Open(string) (io.ReadCloser, error)
	Create(string) (io.WriteCloser, error)
	Mkdir(string) error
	Remove(string) error
	RemoveDirectory(string) error
	Rename(string, string) error
	PosixRename(string, string) error
	Symlink(string, string) error
	Close() error
}

type clientSession struct {
	client *sftp.Client
	ssh    *ssh.Client
}

func (c *clientSession) Lstat(p string) (os.FileInfo, error)     { return c.client.Lstat(p) }
func (c *clientSession) Stat(p string) (os.FileInfo, error)      { return c.client.Stat(p) }
func (c *clientSession) ReadDir(p string) ([]os.FileInfo, error) { return c.client.ReadDir(p) }
func (c *clientSession) ReadLink(p string) (string, error)       { return c.client.ReadLink(p) }
func (c *clientSession) Open(p string) (io.ReadCloser, error)    { return c.client.Open(p) }
func (c *clientSession) Create(p string) (io.WriteCloser, error) { return c.client.Create(p) }
func (c *clientSession) Mkdir(p string) error                    { return c.client.Mkdir(p) }
func (c *clientSession) Remove(p string) error                   { return c.client.Remove(p) }
func (c *clientSession) RemoveDirectory(p string) error          { return c.client.RemoveDirectory(p) }
func (c *clientSession) Rename(oldpath, newpath string) error {
	return c.client.Rename(oldpath, newpath)
}
func (c *clientSession) PosixRename(oldpath, newpath string) error {
	return c.client.PosixRename(oldpath, newpath)
}
func (c *clientSession) Symlink(oldname, newname string) error {
	return c.client.Symlink(oldname, newname)
}

func (c *clientSession) Close() error {
	err := c.client.Close()
	_ = c.ssh.Close()
	return err
}

// SFTPOptions configures the admin SFTP backend.
type SFTPOptions struct {
	Addr           string
	User           string
	KeyPath        string
	KnownHostsPath string
	Root           string
	Timeout        time.Duration
	Now            func() time.Time
}

// SFTPBackend implements FileBackend over SSH/SFTP with root confinement.
type SFTPBackend struct {
	root     string
	timeout  time.Duration
	now      func() time.Time
	dial     func(context.Context) (sftpSession, error)
	mu       sync.Mutex
	inFlight map[string]struct{}
}

// NewSFTPBackend validates SFTP options and creates a backend. It parses the
// client key and known_hosts file fail-fast.
func NewSFTPBackend(opts SFTPOptions) (*SFTPBackend, error) {
	if strings.TrimSpace(opts.Addr) == "" {
		return nil, errors.New("SFTP_ADDR is required")
	}
	host, port, err := net.SplitHostPort(opts.Addr)
	if err != nil || host == "" || port == "" {
		return nil, fmt.Errorf("invalid SFTP_ADDR %q: must be host:port", opts.Addr)
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return nil, fmt.Errorf("invalid SFTP_ADDR %q: invalid port", opts.Addr)
	}
	if strings.TrimSpace(opts.User) == "" {
		return nil, errors.New("SFTP_USER is required")
	}
	if strings.TrimSpace(opts.KeyPath) == "" {
		return nil, errors.New("SFTP_KEY_PATH is required")
	}
	if strings.TrimSpace(opts.KnownHostsPath) == "" {
		return nil, errors.New("SFTP_KNOWN_HOSTS is required")
	}
	if opts.Root == "" || !strings.HasPrefix(opts.Root, "/") || strings.ContainsAny(opts.Root, "\\\x00") {
		return nil, fmt.Errorf("invalid SFTP_ROOT %q: must be an absolute path", opts.Root)
	}
	root := path.Clean(opts.Root)
	if root == "/" {
		return nil, errors.New("invalid SFTP_ROOT \"/\": must not be the filesystem root")
	}
	keyData, err := os.ReadFile(opts.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("read SFTP_KEY_PATH: %w", err)
	}
	key, err := ssh.ParsePrivateKey(keyData)
	if err != nil {
		return nil, fmt.Errorf("parse SFTP_KEY_PATH: %w", err)
	}
	knownHostsData, err := os.ReadFile(opts.KnownHostsPath)
	if err != nil {
		return nil, fmt.Errorf("read SFTP_KNOWN_HOSTS: %w", err)
	}
	if strings.TrimSpace(string(knownHostsData)) == "" {
		return nil, errors.New("SFTP_KNOWN_HOSTS is empty")
	}
	hostKeyCallback, err := knownhosts.New(opts.KnownHostsPath)
	if err != nil {
		return nil, fmt.Errorf("parse SFTP_KNOWN_HOSTS: %w", err)
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultSFTPTimeout
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	dialOpts := opts
	dialOpts.Root = root
	dialOpts.Timeout = timeout
	return &SFTPBackend{
		root:     root,
		timeout:  timeout,
		now:      now,
		inFlight: make(map[string]struct{}),
		dial: func(ctx context.Context) (sftpSession, error) {
			return dialSFTP(ctx, dialOpts, key, hostKeyCallback)
		},
	}, nil
}

func dialSFTP(ctx context.Context, opts SFTPOptions, key ssh.Signer, hostKey ssh.HostKeyCallback) (sftpSession, error) {
	dialer := net.Dialer{Timeout: opts.Timeout}
	rawConn, err := dialer.DialContext(ctx, "tcp", opts.Addr)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(opts.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = rawConn.SetDeadline(deadline)
	config := &ssh.ClientConfig{
		User:            opts.User,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyCallback: hostKey,
		Timeout:         opts.Timeout,
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(rawConn, opts.Addr, config)
	if err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	_ = rawConn.SetDeadline(time.Time{})
	sshClient := ssh.NewClient(sshConn, chans, reqs)
	sftpClient, err := sftp.NewClient(sshClient)
	if err != nil {
		_ = sshClient.Close()
		return nil, err
	}
	return &clientSession{client: sftpClient, ssh: sshClient}, nil
}

func (b *SFTPBackend) withSession(ctx context.Context, fn func(sftpSession) error) error {
	sess, err := b.dial(ctx)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInternal, err)
	}
	defer func() { _ = sess.Close() }()
	return fn(sess)
}

func (b *SFTPBackend) setInFlight(tempAbs string, active bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if active {
		b.inFlight[tempAbs] = struct{}{}
		return
	}
	delete(b.inFlight, tempAbs)
}

func (b *SFTPBackend) isInFlight(tempAbs string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.inFlight[tempAbs]
	return ok
}

func (b *SFTPBackend) abs(rel string) string {
	if rel == "" {
		return b.root
	}
	return joinServerPath(b.root, rel)
}

func mapSFTPError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrInvalidPath) {
		return err
	}
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%w: %v", ErrNotFound, err)
	}
	return fmt.Errorf("%w: %v", ErrInternal, err)
}

const maxSymlinkHops = 40

// resolvePath resolves all symlinks and dot segments using only SFTP Lstat and
// ReadLink, so it does not depend on the server's RealPath semantics.
func resolvePath(sess sftpSession, absPath string) (string, error) {
	if !strings.HasPrefix(absPath, "/") {
		return "", fmt.Errorf("%w: path is not absolute", ErrInvalidPath)
	}
	pending := splitServerPath(absPath)
	current := "/"
	hops := 0
	for len(pending) > 0 {
		segment := pending[0]
		pending = pending[1:]
		if segment == "" || segment == "." {
			continue
		}
		if segment == ".." {
			current = path.Dir(current)
			continue
		}
		next := joinServerPath(current, segment)
		info, err := sess.Lstat(next)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			hops++
			if hops > maxSymlinkHops {
				return "", fmt.Errorf("%w: too many symlink hops", ErrInvalidPath)
			}
			target, err := sess.ReadLink(next)
			if err != nil {
				return "", err
			}
			targetSegments := splitServerPath(target)
			if strings.HasPrefix(target, "/") {
				current = "/"
			}
			pending = append(targetSegments, pending...)
			continue
		}
		current = next
	}
	return current, nil
}

func (b *SFTPBackend) realRoot(sess sftpSession) (string, error) {
	root, err := resolvePath(sess, b.root)
	if err != nil {
		return "", mapSFTPError(err)
	}
	return path.Clean(root), nil
}

func (b *SFTPBackend) resolveParent(sess sftpSession, rel string) (string, string, string, error) {
	if err := validateUploadsPath(rel); err != nil {
		return "", "", "", err
	}
	rootReal, err := b.realRoot(sess)
	if err != nil {
		return "", "", "", err
	}
	parentRel, base := parentAndBase(rel)
	parentAbs := b.root
	if parentRel != "" {
		parentAbs = joinServerPath(b.root, parentRel)
	}
	realParent, err := resolvePath(sess, parentAbs)
	if err != nil {
		return "", "", "", mapSFTPError(err)
	}
	if !withinRoot(rootReal, realParent) {
		return "", "", "", fmt.Errorf("%w: parent escapes root", ErrInvalidPath)
	}
	parentInfo, err := sess.Stat(realParent)
	if err != nil {
		return "", "", "", mapSFTPError(err)
	}
	if !parentInfo.IsDir() {
		return "", "", "", fmt.Errorf("%w: parent is not a directory", ErrInvalidPath)
	}
	return rootReal, realParent, base, nil
}

func (b *SFTPBackend) resolveExistingFollow(sess sftpSession, rel string) (string, string, os.FileInfo, error) {
	if err := validateUploadsPath(rel); err != nil {
		return "", "", nil, err
	}
	rootReal, realParent, base, err := b.resolveParent(sess, rel)
	if err != nil {
		return "", "", nil, err
	}
	lstatPath := joinServerPath(realParent, base)
	realPath, err := resolvePath(sess, lstatPath)
	if err != nil {
		return "", "", nil, mapSFTPError(err)
	}
	if !withinRoot(rootReal, realPath) {
		return "", "", nil, fmt.Errorf("%w: path escapes root", ErrInvalidPath)
	}
	info, err := sess.Lstat(realPath)
	if err != nil {
		return "", "", nil, mapSFTPError(err)
	}
	return rootReal, realPath, info, nil
}

type writeTarget struct {
	rootReal   string
	targetAbs  string
	targetInfo os.FileInfo
}

func (b *SFTPBackend) resolveWriteTarget(sess sftpSession, rel string) (writeTarget, error) {
	if err := validateUploadsPath(rel); err != nil {
		return writeTarget{}, err
	}
	rootReal, realParent, base, err := b.resolveParent(sess, rel)
	if err != nil {
		return writeTarget{}, err
	}
	targetAbs := joinServerPath(realParent, base)
	info, err := sess.Lstat(targetAbs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return writeTarget{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return writeTarget{}, mapSFTPError(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		realTarget, err := resolvePath(sess, targetAbs)
		if err != nil {
			return writeTarget{}, fmt.Errorf("%w: invalid symlink target: %v", ErrConflict, err)
		}
		if !withinRoot(rootReal, realTarget) {
			return writeTarget{}, fmt.Errorf("%w: symlink escapes root", ErrInvalidPath)
		}
		targetInfo, err := sess.Lstat(realTarget)
		if err != nil {
			return writeTarget{}, mapSFTPError(err)
		}
		if targetInfo.IsDir() || !targetInfo.Mode().IsRegular() {
			return writeTarget{}, fmt.Errorf("%w: target is not a regular file", ErrNotRegular)
		}
		return writeTarget{rootReal: rootReal, targetAbs: realTarget, targetInfo: targetInfo}, nil
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return writeTarget{}, fmt.Errorf("%w: target is not a regular file", ErrNotRegular)
	}
	return writeTarget{rootReal: rootReal, targetAbs: targetAbs, targetInfo: info}, nil
}

func (b *SFTPBackend) resolveCreateTarget(sess sftpSession, rel string) (string, error) {
	if err := validateUploadsPath(rel); err != nil {
		return "", err
	}
	_, realParent, base, err := b.resolveParent(sess, rel)
	if err != nil {
		return "", err
	}
	targetAbs := joinServerPath(realParent, base)
	_, err = sess.Lstat(targetAbs)
	if err == nil {
		return "", fmt.Errorf("%w: path already exists", ErrConflict)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", mapSFTPError(err)
	}
	return targetAbs, nil
}

func fileType(info os.FileInfo) string {
	if info.Mode()&os.ModeSymlink != 0 {
		return "symlink"
	}
	if info.IsDir() {
		return "directory"
	}
	return "file"
}

func fileStatFromInfo(rel string, info os.FileInfo, symlinkTarget string, broken, external bool) FileStat {
	return FileStat{
		Path:          rel,
		Type:          fileType(info),
		Size:          info.Size(),
		Mtime:         info.ModTime().UTC(),
		SymlinkTarget: symlinkTarget,
		Broken:        broken,
		External:      external,
	}
}

func symlinkDetails(sess sftpSession, rootReal, lstatPath string) (string, bool, bool) {
	target, err := sess.ReadLink(lstatPath)
	if err != nil {
		return "", true, false
	}
	targetAbs := target
	if !strings.HasPrefix(targetAbs, "/") {
		targetAbs = joinServerPath(path.Dir(lstatPath), target)
	}
	realTarget, err := resolvePath(sess, targetAbs)
	if err != nil {
		return target, true, false
	}
	if !withinRoot(rootReal, realTarget) {
		return target, false, true
	}
	return target, false, false
}

func (b *SFTPBackend) List(ctx context.Context, rel string) ([]FileEntry, error) {
	if err := validatePathOrRoot(rel); err != nil {
		return nil, err
	}
	var entries []FileEntry
	err := b.withSession(ctx, func(sess sftpSession) error {
		rootReal, err := b.realRoot(sess)
		if err != nil {
			return err
		}
		dirAbs := b.abs(rel)
		realDir, err := resolvePath(sess, dirAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		if !withinRoot(rootReal, realDir) {
			return fmt.Errorf("%w: directory escapes root", ErrInvalidPath)
		}
		dirInfo, err := sess.Stat(realDir)
		if err != nil {
			return mapSFTPError(err)
		}
		if !dirInfo.IsDir() {
			return fmt.Errorf("%w: not a directory", ErrInvalidPath)
		}
		items, err := sess.ReadDir(realDir)
		if err != nil {
			return mapSFTPError(err)
		}
		entries = make([]FileEntry, 0, len(items))
		for _, item := range items {
			name := item.Name()
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			if shouldHideEntry(rel, name) {
				childAbs := joinServerPath(realDir, name)
				if strings.HasPrefix(name, adminTempPrefix) {
					if !b.isInFlight(childAbs) && b.now().Sub(item.ModTime()) > tempStaleAge {
						_ = sess.Remove(childAbs)
					}
				}
				continue
			}
			childAbs := joinServerPath(realDir, name)
			entry := FileEntry{
				Name:  name,
				Path:  childRel,
				Type:  fileType(item),
				Size:  item.Size(),
				Mtime: item.ModTime().UTC(),
			}
			if item.Mode()&os.ModeSymlink != 0 {
				target, broken, external := symlinkDetails(sess, rootReal, childAbs)
				entry.SymlinkTarget = target
				entry.Broken = broken
				entry.External = external
			}
			entries = append(entries, entry)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func (b *SFTPBackend) Stat(ctx context.Context, rel string) (FileStat, error) {
	if err := validateUploadsPath(rel); err != nil {
		return FileStat{}, err
	}
	var result FileStat
	err := b.withSession(ctx, func(sess sftpSession) error {
		rootReal, realParent, base, err := b.resolveParent(sess, rel)
		if err != nil {
			return err
		}
		targetAbs := joinServerPath(realParent, base)
		info, err := sess.Lstat(targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		target := ""
		broken, external := false, false
		if info.Mode()&os.ModeSymlink != 0 {
			target, broken, external = symlinkDetails(sess, rootReal, targetAbs)
		}
		result = fileStatFromInfo(rel, info, target, broken, external)
		return nil
	})
	if err != nil {
		return FileStat{}, err
	}
	return result, nil
}

func (b *SFTPBackend) Read(ctx context.Context, rel string, maxBytes int64) ([]byte, FileStat, error) {
	if err := validateUploadsPath(rel); err != nil {
		return nil, FileStat{}, err
	}
	var data []byte
	var stat FileStat
	err := b.withSession(ctx, func(sess sftpSession) error {
		_, realPath, info, err := b.resolveExistingFollow(sess, rel)
		if err != nil {
			return err
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: not a regular file", ErrNotRegular)
		}
		if maxBytes > 0 && info.Size() > maxBytes {
			return ErrTooLarge
		}
		file, err := sess.Open(realPath)
		if err != nil {
			return mapSFTPError(err)
		}
		defer func() { _ = file.Close() }()
		limit := maxBytes + 1
		if maxBytes <= 0 {
			limit = 0
		}
		var reader io.Reader = file
		if limit > 0 {
			reader = io.LimitReader(file, limit)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			return mapSFTPError(err)
		}
		if maxBytes > 0 && int64(len(content)) > maxBytes {
			return ErrTooLarge
		}
		if bytes.IndexByte(content, 0) >= 0 || !utf8.Valid(content) {
			return ErrBinaryFile
		}
		data = content
		stat = fileStatFromInfo(rel, info, "", false, false)
		stat.Type = "file"
		return nil
	})
	if err != nil {
		return nil, FileStat{}, err
	}
	return data, stat, nil
}

func writeFull(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func copyContext(ctx context.Context, dst io.Writer, src io.Reader) error {
	buf := make([]byte, sftpCopyBufferSize)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := src.Read(buf)
		if n > 0 {
			if writeErr := writeFull(dst, buf[:n]); writeErr != nil {
				return writeErr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func newTempSuffix() (string, error) {
	var raw [8]byte
	if _, err := randRead(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (b *SFTPBackend) writeTemp(sess sftpSession, targetAbs string, write func(io.Writer) error) error {
	suffix, err := newTempSuffix()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInternal, err)
	}
	tempAbs := joinServerPath(path.Dir(targetAbs), adminTempPrefix+suffix)
	b.setInFlight(tempAbs, true)
	defer b.setInFlight(tempAbs, false)
	file, err := sess.Create(tempAbs)
	if err != nil {
		return mapSFTPError(err)
	}
	writeErr := write(file)
	if writeErr == nil {
		writeErr = file.Close()
	} else {
		_ = file.Close()
	}
	if writeErr != nil {
		_ = sess.Remove(tempAbs)
		if errors.Is(writeErr, ErrNotFound) || errors.Is(writeErr, ErrInvalidPath) ||
			errors.Is(writeErr, ErrConflict) || errors.Is(writeErr, ErrTooLarge) ||
			errors.Is(writeErr, ErrBinaryFile) || errors.Is(writeErr, ErrNotRegular) ||
			errors.Is(writeErr, ErrNotSymlink) || errors.Is(writeErr, ErrInternal) {
			return writeErr
		}
		return fmt.Errorf("%w: %v", ErrInternal, writeErr)
	}
	if err := sess.PosixRename(tempAbs, targetAbs); err != nil {
		_ = sess.Remove(tempAbs)
		return mapSFTPError(err)
	}
	return nil
}

func (b *SFTPBackend) WriteAtomic(ctx context.Context, rel string, content []byte, expected WritePrecondition) (FileStat, error) {
	if err := validateUploadsPath(rel); err != nil {
		return FileStat{}, err
	}
	var result FileStat
	err := b.withSession(ctx, func(sess sftpSession) error {
		target, err := b.resolveWriteTarget(sess, rel)
		if err != nil {
			return err
		}
		if expected.Size != nil && target.targetInfo.Size() != *expected.Size {
			return fmt.Errorf("%w: file size changed", ErrConflict)
		}
		if expected.Mtime != nil && !target.targetInfo.ModTime().UTC().Equal(expected.Mtime.UTC()) {
			return fmt.Errorf("%w: file mtime changed", ErrConflict)
		}
		if err := b.writeTemp(sess, target.targetAbs, func(w io.Writer) error {
			return writeFull(w, content)
		}); err != nil {
			return err
		}
		info, err := sess.Lstat(target.targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		result = fileStatFromInfo(rel, info, "", false, false)
		result.Type = "file"
		return nil
	})
	if err != nil {
		return FileStat{}, err
	}
	return result, nil
}

func (b *SFTPBackend) CreateFile(ctx context.Context, rel string, content []byte) (FileStat, error) {
	if err := validateUploadsPath(rel); err != nil {
		return FileStat{}, err
	}
	var result FileStat
	err := b.withSession(ctx, func(sess sftpSession) error {
		targetAbs, err := b.resolveCreateTarget(sess, rel)
		if err != nil {
			return err
		}
		if err := b.writeTemp(sess, targetAbs, func(w io.Writer) error {
			return writeFull(w, content)
		}); err != nil {
			return err
		}
		info, err := sess.Lstat(targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		result = fileStatFromInfo(rel, info, "", false, false)
		result.Type = "file"
		return nil
	})
	if err != nil {
		return FileStat{}, err
	}
	return result, nil
}

func (b *SFTPBackend) Mkdir(ctx context.Context, rel string) error {
	if err := validateUploadsPath(rel); err != nil {
		return err
	}
	return b.withSession(ctx, func(sess sftpSession) error {
		targetAbs, err := b.resolveCreateTarget(sess, rel)
		if err != nil {
			return err
		}
		if err := sess.Mkdir(targetAbs); err != nil {
			return mapSFTPError(err)
		}
		return nil
	})
}

func (b *SFTPBackend) Rename(ctx context.Context, from, to string) error {
	if err := validateUploadsPath(from); err != nil {
		return err
	}
	if err := validateUploadsPath(to); err != nil {
		return err
	}
	return b.withSession(ctx, func(sess sftpSession) error {
		_, fromParent, fromBase, err := b.resolveParent(sess, from)
		if err != nil {
			return err
		}
		_, toParent, toBase, err := b.resolveParent(sess, to)
		if err != nil {
			return err
		}
		fromAbs := joinServerPath(fromParent, fromBase)
		toAbs := joinServerPath(toParent, toBase)
		fromInfo, err := sess.Lstat(fromAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		if _, err := sess.Lstat(toAbs); err == nil {
			return fmt.Errorf("%w: destination exists", ErrConflict)
		} else if !errors.Is(err, os.ErrNotExist) {
			return mapSFTPError(err)
		}
		if fromInfo.IsDir() && (toAbs == fromAbs || strings.HasPrefix(toAbs, fromAbs+"/")) {
			return fmt.Errorf("%w: cannot move a directory into itself", ErrInvalidPath)
		}
		if err := sess.Rename(fromAbs, toAbs); err != nil {
			return mapSFTPError(err)
		}
		return nil
	})
}

func (b *SFTPBackend) removeTree(sess sftpSession, dirAbs string) error {
	items, err := sess.ReadDir(dirAbs)
	if err != nil {
		return mapSFTPError(err)
	}
	for _, item := range items {
		childAbs := joinServerPath(dirAbs, item.Name())
		if item.IsDir() && item.Mode()&os.ModeSymlink == 0 {
			if err := b.removeTree(sess, childAbs); err != nil {
				return err
			}
			continue
		}
		if err := sess.Remove(childAbs); err != nil {
			return mapSFTPError(err)
		}
	}
	if err := sess.RemoveDirectory(dirAbs); err != nil {
		return mapSFTPError(err)
	}
	return nil
}

func (b *SFTPBackend) Delete(ctx context.Context, rel string, recursive bool) error {
	if err := validateUploadsPath(rel); err != nil {
		return err
	}
	return b.withSession(ctx, func(sess sftpSession) error {
		_, realParent, base, err := b.resolveParent(sess, rel)
		if err != nil {
			return err
		}
		targetAbs := joinServerPath(realParent, base)
		info, err := sess.Lstat(targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			if err := sess.Remove(targetAbs); err != nil {
				return mapSFTPError(err)
			}
			return nil
		}
		if recursive {
			return b.removeTree(sess, targetAbs)
		}
		items, err := sess.ReadDir(targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		if len(items) > 0 {
			return fmt.Errorf("%w: directory is not empty", ErrConflict)
		}
		if err := sess.RemoveDirectory(targetAbs); err != nil {
			return mapSFTPError(err)
		}
		return nil
	})
}

type readFileHandle struct {
	file   io.ReadCloser
	sess   sftpSession
	stat   FileStat
	closed bool
}

func (h *readFileHandle) Read(p []byte) (int, error) {
	return h.file.Read(p)
}

func (h *readFileHandle) Close() error {
	if h.closed {
		return nil
	}
	h.closed = true
	err := h.file.Close()
	if closeErr := h.sess.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (h *readFileHandle) Stat() FileStat {
	return h.stat
}

func (b *SFTPBackend) OpenRead(ctx context.Context, rel string) (ReadFile, error) {
	if err := validateUploadsPath(rel); err != nil {
		return nil, err
	}
	sess, err := b.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternal, err)
	}
	_, realPath, info, err := b.resolveExistingFollow(sess, rel)
	if err != nil {
		_ = sess.Close()
		return nil, err
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		_ = sess.Close()
		return nil, fmt.Errorf("%w: not a regular file", ErrNotRegular)
	}
	file, err := sess.Open(realPath)
	if err != nil {
		_ = sess.Close()
		return nil, mapSFTPError(err)
	}
	stat := fileStatFromInfo(rel, info, "", false, false)
	stat.Type = "file"
	return &readFileHandle{file: file, sess: sess, stat: stat}, nil
}

func (b *SFTPBackend) Upload(ctx context.Context, rel string, r io.Reader, overwrite bool) (FileStat, error) {
	if err := validateUploadsPath(rel); err != nil {
		return FileStat{}, err
	}
	var result FileStat
	err := b.withSession(ctx, func(sess sftpSession) error {
		rootReal, err := b.realRoot(sess)
		if err != nil {
			return err
		}
		_, realParent, base, err := b.resolveParent(sess, rel)
		if err != nil {
			return err
		}
		targetAbs := joinServerPath(realParent, base)
		info, err := sess.Lstat(targetAbs)
		if err == nil {
			if !overwrite {
				return fmt.Errorf("%w: destination exists", ErrConflict)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				realTarget, err := resolvePath(sess, targetAbs)
				if err != nil {
					return fmt.Errorf("%w: invalid symlink target: %v", ErrConflict, err)
				}
				if !withinRoot(rootReal, realTarget) {
					return fmt.Errorf("%w: symlink escapes root", ErrInvalidPath)
				}
				targetAbs = realTarget
				info, err = sess.Lstat(targetAbs)
				if err != nil {
					return mapSFTPError(err)
				}
			}
			if info.IsDir() || !info.Mode().IsRegular() {
				return fmt.Errorf("%w: target is not a regular file", ErrNotRegular)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return mapSFTPError(err)
		}
		if err := b.writeTemp(sess, targetAbs, func(w io.Writer) error {
			return copyContext(ctx, w, r)
		}); err != nil {
			return err
		}
		info, err = sess.Lstat(targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		result = fileStatFromInfo(rel, info, "", false, false)
		result.Type = "file"
		return nil
	})
	if err != nil {
		return FileStat{}, err
	}
	return result, nil
}

func (b *SFTPBackend) Symlink(ctx context.Context, aliasPath, targetPath string) (string, error) {
	if err := validateUploadsPath(aliasPath); err != nil {
		return "", err
	}
	if err := validateUploadsPath(targetPath); err != nil {
		return "", err
	}
	var createdTarget string
	err := b.withSession(ctx, func(sess sftpSession) error {
		rootReal, err := b.realRoot(sess)
		if err != nil {
			return err
		}
		_, realAliasParent, aliasBase, err := b.resolveParent(sess, aliasPath)
		if err != nil {
			return err
		}
		aliasAbs := joinServerPath(realAliasParent, aliasBase)
		if _, err := sess.Lstat(aliasAbs); err == nil {
			return fmt.Errorf("%w: alias path already exists", ErrConflict)
		} else if !errors.Is(err, os.ErrNotExist) {
			return mapSFTPError(err)
		}
		targetAbs := b.abs(targetPath)
		targetReal, err := resolvePath(sess, targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		if !withinRoot(rootReal, targetReal) {
			return fmt.Errorf("%w: target escapes root", ErrInvalidPath)
		}
		if realAliasParent == targetReal || strings.HasPrefix(realAliasParent, targetReal+"/") {
			return fmt.Errorf("%w: target is an ancestor of alias", ErrInvalidPath)
		}
		relTarget := relativeServerPath(realAliasParent, targetReal)
		if err := sess.Symlink(relTarget, aliasAbs); err != nil {
			return mapSFTPError(err)
		}
		createdTarget = relTarget
		return nil
	})
	if err != nil {
		return "", err
	}
	return createdTarget, nil
}

func (b *SFTPBackend) RemoveSymlink(ctx context.Context, rel string) error {
	if err := validateUploadsPath(rel); err != nil {
		return err
	}
	return b.withSession(ctx, func(sess sftpSession) error {
		_, realParent, base, err := b.resolveParent(sess, rel)
		if err != nil {
			return err
		}
		targetAbs := joinServerPath(realParent, base)
		info, err := sess.Lstat(targetAbs)
		if err != nil {
			return mapSFTPError(err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return ErrNotSymlink
		}
		if err := sess.Remove(targetAbs); err != nil {
			return mapSFTPError(err)
		}
		return nil
	})
}

func (b *SFTPBackend) cleanupDir(sess sftpSession, dirAbs string) error {
	items, err := sess.ReadDir(dirAbs)
	if err != nil {
		return mapSFTPError(err)
	}
	for _, item := range items {
		name := item.Name()
		if name == "." || name == ".." {
			continue
		}
		childAbs := joinServerPath(dirAbs, name)
		if strings.HasPrefix(name, adminTempPrefix) {
			if !b.isInFlight(childAbs) {
				_ = sess.Remove(childAbs)
			}
			continue
		}
		if item.IsDir() && item.Mode()&os.ModeSymlink == 0 {
			if name == ".git" {
				continue
			}
			if err := b.cleanupDir(sess, childAbs); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *SFTPBackend) CleanupTemps(ctx context.Context) error {
	return b.withSession(ctx, func(sess sftpSession) error {
		rootReal, err := b.realRoot(sess)
		if err != nil {
			return err
		}
		return b.cleanupDir(sess, rootReal)
	})
}

func (b *SFTPBackend) ResolveRoot(ctx context.Context) (string, error) {
	var root string
	err := b.withSession(ctx, func(sess sftpSession) error {
		realRoot, err := b.realRoot(sess)
		if err != nil {
			return err
		}
		info, err := sess.Stat(realRoot)
		if err != nil {
			return mapSFTPError(err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: root is not a directory", ErrInvalidPath)
		}
		root = realRoot
		return nil
	})
	if err != nil {
		return "", err
	}
	return root, nil
}
