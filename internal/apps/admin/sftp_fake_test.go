package admin

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func rootDirInfo() os.FileInfo {
	return testFileInfo{name: "root", mode: os.ModeDir | 0o755, modTime: fixedMtime}
}
func dirInfo(name string) os.FileInfo {
	return testFileInfo{name: name, mode: os.ModeDir | 0o755, modTime: fixedMtime}
}
func regularInfo(name string, size int64) os.FileInfo {
	return testFileInfo{name: name, size: size, mode: 0o644, modTime: fixedMtime}
}
func symlinkInfo(name string) os.FileInfo {
	return testFileInfo{name: name, size: 4, mode: os.ModeSymlink | 0o777, modTime: fixedMtime}
}

func baseFakeSession() *fakeSession {
	return &fakeSession{
		lstatFn: func(p string) (os.FileInfo, error) {
			switch p {
			case "/root":
				return rootDirInfo(), nil
			case "/root/dir":
				return dirInfo("dir"), nil
			case "/root/file":
				return regularInfo("file", 10), nil
			case "/root/target":
				return regularInfo("target", 10), nil
			case "/root/link":
				return symlinkInfo("link"), nil
			default:
				return nil, os.ErrNotExist
			}
		},
		statFn: func(p string) (os.FileInfo, error) {
			return rootDirInfo(), nil
		},
		readLinkFn: func(p string) (string, error) { return "target", nil },
	}
}

type fakeWriteCloser struct {
	writeErr error
	closeErr error
	zero     bool
	data     []byte
}

func (w *fakeWriteCloser) Write(p []byte) (int, error) {
	if w.writeErr != nil {
		return 0, w.writeErr
	}
	if w.zero {
		return 0, nil
	}
	w.data = append(w.data, p...)
	return len(p), nil
}
func (w *fakeWriteCloser) Close() error { return w.closeErr }

type errorReadCloser struct {
	readErr  error
	closeErr error
	data     []byte
	pos      int
}

func (r *errorReadCloser) Read(p []byte) (int, error) {
	if r.readErr != nil {
		return 0, r.readErr
	}
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}
func (r *errorReadCloser) Close() error { return r.closeErr }

func TestMapSFTPErrorsAndResolvePath(t *testing.T) {
	if mapSFTPError(nil) != nil {
		t.Error("mapSFTPError(nil) != nil")
	}
	if !errors.Is(mapSFTPError(os.ErrNotExist), ErrNotFound) {
		t.Error("mapSFTPError(os.ErrNotExist)")
	}
	if !errors.Is(mapSFTPError(ErrInvalidPath), ErrInvalidPath) {
		t.Error("mapSFTPError(ErrInvalidPath)")
	}
	if !errors.Is(mapSFTPError(errors.New("boom")), ErrInternal) {
		t.Error("mapSFTPError(other)")
	}

	if _, err := resolvePath(nil, "relative"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("relative path error = %v", err)
	}
	sess := baseFakeSession()
	if got, err := resolvePath(sess, "/root/./file"); err != nil || got != "/root/file" {
		t.Errorf("dot resolve = %q %v", got, err)
	}

	loopSess := &fakeSession{
		lstatFn:    func(string) (os.FileInfo, error) { return symlinkInfo("loop"), nil },
		readLinkFn: func(string) (string, error) { return "loop", nil },
	}
	if _, err := resolvePath(loopSess, "/root/loop"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("loop error = %v", err)
	}

	linkErrSess := &fakeSession{
		lstatFn:    func(string) (os.FileInfo, error) { return symlinkInfo("link"), nil },
		readLinkFn: func(string) (string, error) { return "", errors.New("readlink failed") },
	}
	if _, err := resolvePath(linkErrSess, "/root/link"); err == nil {
		t.Error("readlink error expected")
	}
}

func TestResolveHelperErrors(t *testing.T) {
	ctx := context.Background()
	backend := fakeBackend(baseFakeSession())
	if _, _, _, err := backend.resolveParent(baseFakeSession(), "../bad"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("resolveParent validation = %v", err)
	}
	missingRoot := baseFakeSession()
	missingRoot.lstatFn = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	if _, _, _, err := backend.resolveParent(missingRoot, "file"); !errors.Is(err, ErrNotFound) {
		t.Errorf("resolveParent realRoot = %v", err)
	}
	statErr := baseFakeSession()
	statErr.statFn = func(string) (os.FileInfo, error) { return nil, errors.New("stat failed") }
	if _, _, _, err := backend.resolveParent(statErr, "file"); !errors.Is(err, ErrInternal) {
		t.Errorf("resolveParent stat = %v", err)
	}

	if _, _, _, err := backend.resolveExistingFollow(baseFakeSession(), "../bad"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("resolveExistingFollow validation = %v", err)
	}
	if _, _, _, err := backend.resolveExistingFollow(missingRoot, "file"); !errors.Is(err, ErrNotFound) {
		t.Errorf("resolveExistingFollow resolveParent = %v", err)
	}
	lstatErrSess := baseFakeSession()
	calls := 0
	lstatErrSess.lstatFn = func(p string) (os.FileInfo, error) {
		if p == "/root/file" {
			calls++
			if calls == 1 {
				return regularInfo("file", 3), nil
			}
			return nil, errors.New("lstat failed")
		}
		if p == "/root" {
			return rootDirInfo(), nil
		}
		return nil, os.ErrNotExist
	}
	if _, _, _, err := backend.resolveExistingFollow(lstatErrSess, "file"); !errors.Is(err, ErrInternal) {
		t.Errorf("resolveExistingFollow lstat = %v", err)
	}

	if _, err := backend.resolveWriteTarget(baseFakeSession(), "../bad"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("resolveWriteTarget validation = %v", err)
	}
	if _, err := backend.resolveWriteTarget(missingRoot, "file"); !errors.Is(err, ErrNotFound) {
		t.Errorf("resolveWriteTarget resolveParent = %v", err)
	}
	targetLstatErr := baseFakeSession()
	targetLstatErr.lstatFn = func(p string) (os.FileInfo, error) {
		if p == "/root" {
			return rootDirInfo(), nil
		}
		return nil, errors.New("lstat failed")
	}
	if _, err := backend.resolveWriteTarget(targetLstatErr, "file"); !errors.Is(err, ErrInternal) {
		t.Errorf("resolveWriteTarget lstat = %v", err)
	}
	symlinkTargetErr := baseFakeSession()
	targetCalls := 0
	symlinkTargetErr.lstatFn = func(p string) (os.FileInfo, error) {
		switch p {
		case "/root":
			return rootDirInfo(), nil
		case "/root/link":
			return symlinkInfo("link"), nil
		case "/root/target":
			targetCalls++
			if targetCalls == 1 {
				return regularInfo("target", 10), nil
			}
			return nil, errors.New("lstat target failed")
		}
		return nil, os.ErrNotExist
	}
	if _, err := backend.resolveWriteTarget(symlinkTargetErr, "link"); !errors.Is(err, ErrInternal) {
		t.Errorf("resolveWriteTarget symlink target lstat = %v", err)
	}

	if _, err := backend.resolveCreateTarget(baseFakeSession(), "../bad"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("resolveCreateTarget validation = %v", err)
	}
	if _, err := backend.resolveCreateTarget(missingRoot, "file"); !errors.Is(err, ErrNotFound) {
		t.Errorf("resolveCreateTarget resolveParent = %v", err)
	}
	if _, err := backend.resolveCreateTarget(targetLstatErr, "file"); !errors.Is(err, ErrInternal) {
		t.Errorf("resolveCreateTarget lstat = %v", err)
	}

	readLinkErr := baseFakeSession()
	readLinkErr.readLinkFn = func(string) (string, error) { return "", errors.New("readlink") }
	if target, broken, external := symlinkDetails(readLinkErr, "/root", "/root/link"); target != "" || !broken || external {
		t.Errorf("symlinkDetails readlink error = %q %v %v", target, broken, external)
	}
	_ = ctx
}

func TestBackendSessionFailureBranches(t *testing.T) {
	ctx := context.Background()

	t.Run("list stat and readdir errors", func(t *testing.T) {
		sess := baseFakeSession()
		sess.statFn = func(string) (os.FileInfo, error) { return nil, errors.New("stat") }
		if _, err := fakeBackend(sess).List(ctx, ""); !errors.Is(err, ErrInternal) {
			t.Errorf("List stat error = %v", err)
		}
		sess = baseFakeSession()
		sess.readDirFn = func(string) ([]os.FileInfo, error) { return nil, errors.New("readdir") }
		if _, err := fakeBackend(sess).List(ctx, ""); !errors.Is(err, ErrInternal) {
			t.Errorf("List readdir error = %v", err)
		}
	})

	t.Run("read open and content errors", func(t *testing.T) {
		sess := baseFakeSession()
		sess.openFn = func(string) (io.ReadCloser, error) { return nil, errors.New("open") }
		if _, _, err := fakeBackend(sess).Read(ctx, "file", 100); !errors.Is(err, ErrInternal) {
			t.Errorf("Read open error = %v", err)
		}
		sess = baseFakeSession()
		sess.openFn = func(string) (io.ReadCloser, error) {
			return &errorReadCloser{readErr: errors.New("read")}, nil
		}
		if _, _, err := fakeBackend(sess).Read(ctx, "file", 100); !errors.Is(err, ErrInternal) {
			t.Errorf("Read content error = %v", err)
		}
		sess = baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			if p == "/root/file" {
				return regularInfo("file", 1), nil
			}
			return nil, os.ErrNotExist
		}
		sess.openFn = func(string) (io.ReadCloser, error) {
			return &errorReadCloser{data: []byte("abc")}, nil
		}
		if _, _, err := fakeBackend(sess).Read(ctx, "file", 2); !errors.Is(err, ErrTooLarge) {
			t.Errorf("Read limit error = %v", err)
		}
	})

	t.Run("write helpers and writeTemp errors", func(t *testing.T) {
		if err := writeFull(errorWriter{}, []byte("x")); err == nil {
			t.Error("writeFull error writer expected error")
		}
		if err := writeFull(zeroWriter{}, []byte("x")); !errors.Is(err, io.ErrShortWrite) {
			t.Errorf("writeFull zero writer = %v", err)
		}
		if err := writeFull(&partialWriter{}, []byte("abc")); err != nil {
			t.Errorf("writeFull partial = %v", err)
		}
		if err := copyContext(context.Background(), errorWriter{}, strings.NewReader("abc")); err == nil {
			t.Error("copyContext write error expected")
		}
		if err := copyContext(context.Background(), io.Discard, errorReader{}); err == nil || errors.Is(err, io.EOF) {
			t.Errorf("copyContext read error = %v", err)
		}
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		if err := copyContext(canceled, io.Discard, strings.NewReader("abc")); !errors.Is(err, context.Canceled) {
			t.Errorf("copyContext canceled = %v", err)
		}

		oldRand := randRead
		randRead = func([]byte) (int, error) { return 0, errors.New("rand failed") }
		if _, err := newTempSuffix(); err == nil {
			t.Error("newTempSuffix expected error")
		}
		backend := fakeBackend(baseFakeSession())
		if err := backend.writeTemp(nil, "/root/file", func(io.Writer) error { return nil }); !errors.Is(err, ErrInternal) {
			t.Errorf("writeTemp suffix error = %v", err)
		}
		randRead = oldRand

		sess := baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) { return nil, errors.New("create") }
		if err := backend.writeTemp(sess, "/root/file", func(io.Writer) error { return nil }); !errors.Is(err, ErrInternal) {
			t.Errorf("writeTemp create error = %v", err)
		}

		sess = baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) {
			return &fakeWriteCloser{writeErr: errors.New("write")}, nil
		}
		if err := backend.writeTemp(sess, "/root/file", func(w io.Writer) error {
			_, err := w.Write([]byte("x"))
			return err
		}); !errors.Is(err, ErrInternal) {
			t.Errorf("writeTemp write error = %v", err)
		}

		sess = baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) { return &fakeWriteCloser{}, nil }
		if err := backend.writeTemp(sess, "/root/file", func(io.Writer) error { return ErrConflict }); !errors.Is(err, ErrConflict) {
			t.Errorf("writeTemp sentinel error = %v", err)
		}
		if err := backend.writeTemp(sess, "/root/file", func(io.Writer) error { return errors.New("plain") }); !errors.Is(err, ErrInternal) {
			t.Errorf("writeTemp plain error = %v", err)
		}

		sess = baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) {
			return &fakeWriteCloser{closeErr: errors.New("close")}, nil
		}
		if err := backend.writeTemp(sess, "/root/file", func(io.Writer) error { return nil }); !errors.Is(err, ErrInternal) {
			t.Errorf("writeTemp close error = %v", err)
		}

		sess = baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) { return &fakeWriteCloser{}, nil }
		sess.posixRenameFn = func(string, string) error { return errors.New("rename") }
		if err := backend.writeTemp(sess, "/root/file", func(io.Writer) error { return nil }); !errors.Is(err, ErrInternal) {
			t.Errorf("writeTemp rename error = %v", err)
		}
	})

	t.Run("write atomic and create errors", func(t *testing.T) {
		sess := baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) { return nil, errors.New("create") }
		if _, err := fakeBackend(sess).WriteAtomic(ctx, "file", []byte("x"), WritePrecondition{}); !errors.Is(err, ErrInternal) {
			t.Errorf("WriteAtomic create error = %v", err)
		}

		sess = baseFakeSession()
		calls := 0
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			if p == "/root/file" {
				calls++
				if calls == 1 {
					return regularInfo("file", 1), nil
				}
				return nil, errors.New("lstat after write")
			}
			return nil, os.ErrNotExist
		}
		sess.createFn = func(string) (io.WriteCloser, error) { return &fakeWriteCloser{}, nil }
		if _, err := fakeBackend(sess).WriteAtomic(ctx, "file", []byte("x"), WritePrecondition{}); !errors.Is(err, ErrInternal) {
			t.Errorf("WriteAtomic post-lstat error = %v", err)
		}

		sess = baseFakeSession()
		sess.createFn = func(string) (io.WriteCloser, error) { return nil, errors.New("create") }
		if _, err := fakeBackend(sess).CreateFile(ctx, "newfile", []byte("x")); !errors.Is(err, ErrInternal) {
			t.Errorf("CreateFile create error = %v", err)
		}
		sess = baseFakeSession()
		calls = 0
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			if p == "/root/file" {
				calls++
				if calls == 1 {
					return nil, os.ErrNotExist
				}
				return nil, errors.New("lstat after create")
			}
			return nil, os.ErrNotExist
		}
		sess.createFn = func(string) (io.WriteCloser, error) { return &fakeWriteCloser{}, nil }
		if _, err := fakeBackend(sess).CreateFile(ctx, "file", []byte("x")); !errors.Is(err, ErrInternal) {
			t.Errorf("CreateFile post-lstat error = %v", err)
		}
	})

	t.Run("mkdir rename delete errors", func(t *testing.T) {
		sess := baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			return nil, os.ErrNotExist
		}
		sess.mkdirFn = func(string) error { return errors.New("mkdir") }
		if err := fakeBackend(sess).Mkdir(ctx, "newdir"); !errors.Is(err, ErrInternal) {
			t.Errorf("Mkdir error = %v", err)
		}

		missingRoot := baseFakeSession()
		missingRoot.lstatFn = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
		if err := fakeBackend(missingRoot).Rename(ctx, "file", "to"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Rename from parent error = %v", err)
		}
		sess = baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			switch p {
			case "/root":
				return rootDirInfo(), nil
			case "/root/file":
				return regularInfo("file", 1), nil
			case "/root/to":
				return nil, errors.New("lstat to failed")
			}
			return nil, os.ErrNotExist
		}
		if err := fakeBackend(sess).Rename(ctx, "file", "to"); !errors.Is(err, ErrInternal) {
			t.Errorf("Rename destination lstat error = %v", err)
		}
		sess = baseFakeSession()
		sess.renameFn = func(string, string) error { return errors.New("rename") }
		if err := fakeBackend(sess).Rename(ctx, "file", "to"); !errors.Is(err, ErrInternal) {
			t.Errorf("Rename op error = %v", err)
		}

		if err := fakeBackend(baseFakeSession()).removeTree(&fakeSession{
			readDirFn: func(string) ([]os.FileInfo, error) { return nil, errors.New("readdir") },
		}, "/root/dir"); !errors.Is(err, ErrInternal) {
			t.Errorf("removeTree readdir error = %v", err)
		}
		nestedErr := fakeBackend(baseFakeSession()).removeTree(&fakeSession{
			readDirFn: func(p string) ([]os.FileInfo, error) {
				if p == "/root/dir" {
					return []os.FileInfo{dirInfo("sub")}, nil
				}
				return nil, errors.New("nested readdir")
			},
		}, "/root/dir")
		if !errors.Is(nestedErr, ErrInternal) {
			t.Errorf("removeTree recursive error = %v", nestedErr)
		}
		removeErr := fakeBackend(baseFakeSession()).removeTree(&fakeSession{
			readDirFn: func(string) ([]os.FileInfo, error) { return []os.FileInfo{regularInfo("f", 1)}, nil },
			removeFn:  func(string) error { return errors.New("remove") },
		}, "/root/dir")
		if !errors.Is(removeErr, ErrInternal) {
			t.Errorf("removeTree remove error = %v", removeErr)
		}
		removeDirErr := fakeBackend(baseFakeSession()).removeTree(&fakeSession{
			readDirFn:   func(string) ([]os.FileInfo, error) { return nil, nil },
			removeDirFn: func(string) error { return errors.New("rmdir") },
		}, "/root/dir")
		if !errors.Is(removeDirErr, ErrInternal) {
			t.Errorf("removeTree rmdir error = %v", removeDirErr)
		}

		if err := fakeBackend(missingRoot).Delete(ctx, "file", false); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete resolveParent error = %v", err)
		}
		sess = baseFakeSession()
		sess.removeFn = func(string) error { return errors.New("remove") }
		if err := fakeBackend(sess).Delete(ctx, "file", false); !errors.Is(err, ErrInternal) {
			t.Errorf("Delete remove error = %v", err)
		}
		sess = baseFakeSession()
		sess.readDirFn = func(string) ([]os.FileInfo, error) { return nil, errors.New("readdir") }
		if err := fakeBackend(sess).Delete(ctx, "dir", false); !errors.Is(err, ErrInternal) {
			t.Errorf("Delete readdir error = %v", err)
		}
		sess = baseFakeSession()
		sess.readDirFn = func(string) ([]os.FileInfo, error) { return nil, nil }
		sess.removeDirFn = func(string) error { return errors.New("rmdir") }
		if err := fakeBackend(sess).Delete(ctx, "dir", false); !errors.Is(err, ErrInternal) {
			t.Errorf("Delete rmdir error = %v", err)
		}
	})

	t.Run("open read handle errors and close branches", func(t *testing.T) {
		dialErr := fakeBackend(baseFakeSession())
		dialErr.dial = func(context.Context) (sftpSession, error) { return nil, errors.New("dial") }
		if _, err := dialErr.OpenRead(ctx, "file"); !errors.Is(err, ErrInternal) {
			t.Errorf("OpenRead dial error = %v", err)
		}
		sess := baseFakeSession()
		sess.openFn = func(string) (io.ReadCloser, error) { return nil, errors.New("open") }
		if _, err := fakeBackend(sess).OpenRead(ctx, "file"); !errors.Is(err, ErrInternal) {
			t.Errorf("OpenRead open error = %v", err)
		}

		sess = baseFakeSession()
		sess.closeFn = func() error { return errors.New("session close") }
		handle := &readFileHandle{
			file: &errorReadCloser{closeErr: errors.New("file close")},
			sess: sess,
		}
		if err := handle.Close(); err == nil || err.Error() != "file close" {
			t.Errorf("handle close file error = %v", err)
		}
		handle = &readFileHandle{
			file: &errorReadCloser{},
			sess: sess,
		}
		if err := handle.Close(); err == nil || err.Error() != "session close" {
			t.Errorf("handle close session error = %v", err)
		}
	})

	t.Run("upload error branches", func(t *testing.T) {
		missingRoot := baseFakeSession()
		missingRoot.lstatFn = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
		if _, err := fakeBackend(missingRoot).Upload(ctx, "file", strings.NewReader("x"), false); !errors.Is(err, ErrNotFound) {
			t.Errorf("Upload realRoot error = %v", err)
		}

		sess := baseFakeSession()
		calls := 0
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			switch p {
			case "/root":
				return rootDirInfo(), nil
			case "/root/link":
				return symlinkInfo("link"), nil
			case "/root/target":
				calls++
				if calls == 1 {
					return regularInfo("target", 1), nil
				}
				return nil, errors.New("lstat target failed")
			}
			return nil, os.ErrNotExist
		}
		if _, err := fakeBackend(sess).Upload(ctx, "link", strings.NewReader("x"), true); !errors.Is(err, ErrInternal) {
			t.Errorf("Upload symlink target lstat error = %v", err)
		}

		sess = baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			return nil, errors.New("lstat target failed")
		}
		if _, err := fakeBackend(sess).Upload(ctx, "file", strings.NewReader("x"), false); !errors.Is(err, ErrInternal) {
			t.Errorf("Upload target lstat error = %v", err)
		}

		sess = baseFakeSession()
		calls = 0
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			if p == "/root/file" {
				calls++
				if calls == 1 {
					return nil, os.ErrNotExist
				}
				return nil, errors.New("lstat after upload failed")
			}
			return nil, os.ErrNotExist
		}
		sess.createFn = func(string) (io.WriteCloser, error) { return &fakeWriteCloser{}, nil }
		if _, err := fakeBackend(sess).Upload(ctx, "file", strings.NewReader("x"), false); !errors.Is(err, ErrInternal) {
			t.Errorf("Upload post-lstat error = %v", err)
		}
	})

	t.Run("symlink and remove symlink errors", func(t *testing.T) {
		missingRoot := baseFakeSession()
		missingRoot.lstatFn = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
		if _, err := fakeBackend(missingRoot).Symlink(ctx, "alias", "file"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Symlink realRoot error = %v", err)
		}
		sess := baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			return nil, os.ErrNotExist
		}
		// Alias parent is /root (exists), alias itself is missing, target /root/missing is missing.
		if _, err := fakeBackend(sess).Symlink(ctx, "alias", "missing"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Symlink target resolve error = %v", err)
		}
		sess = baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			switch p {
			case "/root/missing":
				return nil, os.ErrNotExist
			case "/root":
				return rootDirInfo(), nil
			case "/root/alias":
				return nil, os.ErrNotExist
			}
			return nil, os.ErrNotExist
		}
		// Make alias parent missing to cover resolveParent error in Symlink.
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			if p == "/root" {
				return rootDirInfo(), nil
			}
			if p == "/root/alias" {
				return regularInfo("alias", 1), nil
			}
			return nil, os.ErrNotExist
		}
		// alias existing branch covered by real tests; target permission branch in Upload etc.
		sess = baseFakeSession()
		sess.lstatFn = func(p string) (os.FileInfo, error) {
			switch p {
			case "/root":
				return rootDirInfo(), nil
			case "/root/alias":
				return nil, errors.New("lstat alias failed")
			}
			return nil, os.ErrNotExist
		}
		if _, err := fakeBackend(sess).Symlink(ctx, "alias", "file"); !errors.Is(err, ErrInternal) {
			t.Errorf("Symlink alias lstat error = %v", err)
		}
		sess = baseFakeSession()
		sess.symlinkFn = func(string, string) error { return errors.New("symlink") }
		if _, err := fakeBackend(sess).Symlink(ctx, "alias", "file"); !errors.Is(err, ErrInternal) {
			t.Errorf("Symlink op error = %v", err)
		}
		// Alias parent missing: root exists, parent /root/missing missing.
		sess = baseFakeSession()
		if _, err := fakeBackend(sess).Symlink(ctx, "missing/alias", "file"); !errors.Is(err, ErrNotFound) {
			t.Errorf("Symlink alias parent error = %v", err)
		}

		if err := fakeBackend(missingRoot).RemoveSymlink(ctx, "link"); !errors.Is(err, ErrNotFound) {
			t.Errorf("RemoveSymlink parent error = %v", err)
		}
		sess = baseFakeSession()
		sess.removeFn = func(string) error { return errors.New("remove") }
		if err := fakeBackend(sess).RemoveSymlink(ctx, "link"); !errors.Is(err, ErrInternal) {
			t.Errorf("RemoveSymlink remove error = %v", err)
		}
	})

	t.Run("cleanup and resolve root errors", func(t *testing.T) {
		sess := &fakeSession{readDirFn: func(string) ([]os.FileInfo, error) { return nil, errors.New("readdir") }}
		if err := fakeBackend(baseFakeSession()).cleanupDir(sess, "/root"); !errors.Is(err, ErrInternal) {
			t.Errorf("cleanupDir readdir error = %v", err)
		}
		dotSess := &fakeSession{
			readDirFn: func(string) ([]os.FileInfo, error) {
				return []os.FileInfo{
					testFileInfo{name: ".", mode: os.ModeDir},
					testFileInfo{name: "..", mode: os.ModeDir},
				}, nil
			},
		}
		if err := fakeBackend(baseFakeSession()).cleanupDir(dotSess, "/root"); err != nil {
			t.Errorf("cleanupDir dot entries = %v", err)
		}
		nestedErr := fakeBackend(baseFakeSession()).cleanupDir(&fakeSession{
			readDirFn: func(p string) ([]os.FileInfo, error) {
				if p == "/root" {
					return []os.FileInfo{dirInfo("sub")}, nil
				}
				return nil, errors.New("nested readdir")
			},
		}, "/root")
		if !errors.Is(nestedErr, ErrInternal) {
			t.Errorf("cleanupDir nested error = %v", nestedErr)
		}

		sess = baseFakeSession()
		sess.statFn = func(string) (os.FileInfo, error) { return nil, errors.New("stat") }
		if _, err := fakeBackend(sess).ResolveRoot(ctx); !errors.Is(err, ErrInternal) {
			t.Errorf("ResolveRoot stat error = %v", err)
		}
	})
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }

type zeroWriter struct{}

func (zeroWriter) Write([]byte) (int, error) { return 0, nil }

type partialWriter struct {
	data []byte
}

func (w *partialWriter) Write(p []byte) (int, error) {
	if len(p) > 1 {
		p = p[:1]
	}
	w.data = append(w.data, p...)
	return len(p), nil
}
