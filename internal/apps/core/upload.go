package core

import (
	"errors"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/iwwwanow/owo/internal/apps/core/content"
	"github.com/iwwwanow/owo/internal/packages/contracts"
	"github.com/iwwwanow/owo/internal/packages/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type uploadFile interface {
	io.Reader
	io.Seeker
	io.Closer
	Stat() (os.FileInfo, error)
}

var openUploadFile = func(path string) (uploadFile, error) {
	return os.Open(path)
}

func (s *Server) safeStaticPath(staticDir, requestPath string) (string, bool) {
	rel := strings.TrimPrefix(requestPath, "/")
	if domain.IsServiceTmpPath(rel) || domain.IsSensitiveUploadPath(rel) {
		return "", false
	}
	fullPath, err := content.SafeJoin(staticDir, requestPath)
	if err != nil {
		return "", false
	}
	if _, err := os.Lstat(fullPath); err != nil {
		return "", false
	}
	relTarget, realPath, err := content.ResolveWithinRoot(staticDir, fullPath)
	if err != nil {
		s.logger.Warn("static path rejected", "path", requestPath, "error", err)
		return "", false
	}
	if domain.IsSensitiveUploadPath(relTarget) {
		return "", false
	}
	return realPath, true
}

func (s *Server) OpenUpload(req *contracts.OpenUploadRequest, stream grpc.ServerStreamingServer[contracts.OpenUploadResponse]) error {
	if err := s.requireFeature(domain.FeatureCoreFiles); err != nil {
		return err
	}
	resolved := content.ResolveTransliteratedPath(s.store.Root(), req.GetPath())
	if req.GetPath() != "" && resolved == "" {
		return status.Error(codes.NotFound, "not found")
	}
	realPath, ok := s.safeStaticPath(s.store.Root(), resolved)
	if !ok {
		return status.Error(codes.NotFound, "not found")
	}

	servedPath := realPath
	resizeBranch := false
	if req.GetResize() && !domain.IsVideoExt(realPath) {
		resizeBranch = true
		width := strconv.Itoa(int(req.GetWidth()))
		height := strconv.Itoa(int(req.GetHeight()))
		resizedPath, err := s.cache.ResizedPath(resolved, width, height)
		if err != nil {
			resizedPath = filepath.Join(s.store.Root(), resolved)
		}
		servedPath = resizedPath
	}

	f, err := openUploadFile(servedPath)
	if err != nil {
		return status.Error(codes.Internal, "open upload failed")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return status.Error(codes.Internal, "stat upload failed")
	}
	if info.IsDir() {
		return status.Error(codes.NotFound, "not found")
	}

	contentType := uploadContentType(realPath, servedPath, resizeBranch)
	filename := filepath.Base(servedPath)
	resized := servedPath != filepath.Join(s.store.Root(), resolved) && resizeBranch
	if err := stream.Send(&contracts.OpenUploadResponse{
		Kind: &contracts.OpenUploadResponse_Metadata{
			Metadata: &contracts.UploadMetadata{
				Size:        uint64(info.Size()),
				ModTime:     timestamppb.New(info.ModTime()),
				ContentType: contentType,
				Filename:    filename,
				Resized:     resized,
			},
		},
	}); err != nil {
		return err
	}

	size := uint64(info.Size())
	offset := req.GetOffset()
	if offset >= size {
		return nil
	}
	if offset > 0 {
		if _, err := f.Seek(int64(offset), io.SeekStart); err != nil {
			return status.Error(codes.Internal, "seek upload failed")
		}
	}
	remaining := size - offset
	if length := req.GetLength(); length > 0 && length < remaining {
		remaining = length
	}
	return streamUploadData(stream, f, remaining)
}

func uploadContentType(realPath, servedPath string, resize bool) string {
	ext := strings.ToLower(filepath.Ext(realPath))
	if resize {
		switch ext {
		case ".png":
			return "image/png"
		case ".jpg", ".jpeg":
			return "image/jpeg"
		case ".webp":
			return "image/webp"
		}
	} else {
		switch ext {
		case ".css":
			return "text/css"
		case ".js":
			return "application/javascript"
		case ".png":
			return "image/png"
		case ".jpg", ".jpeg":
			return "image/jpeg"
		case ".svg":
			return "image/svg+xml"
		case ".mp4":
			return "video/mp4"
		case ".webm":
			return "video/webm"
		case ".mov":
			return "video/quicktime"
		}
	}
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(servedPath))); ct != "" {
		return ct
	}
	return mime.TypeByExtension(ext)
}

func streamUploadData(stream grpc.ServerStreamingServer[contracts.OpenUploadResponse], reader io.Reader, remaining uint64) error {
	buf := make([]byte, 32*1024)
	for remaining > 0 {
		readSize := len(buf)
		if uint64(readSize) > remaining {
			readSize = int(remaining)
		}
		n, err := reader.Read(buf[:readSize])
		if n > 0 {
			chunk := append([]byte(nil), buf[:n]...)
			if sendErr := stream.Send(&contracts.OpenUploadResponse{
				Kind: &contracts.OpenUploadResponse_Data{Data: chunk},
			}); sendErr != nil {
				return sendErr
			}
			remaining -= uint64(n)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return status.Error(codes.Internal, err.Error())
		}
	}
	return nil
}
