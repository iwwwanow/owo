package extensions

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/iwwwanow/owo/internal/packages/layout"
)

var (
	jsMarker        = regexp.MustCompile(`^// OWO(?:[ \t].*)?\r?$`)
	luaMarker       = regexp.MustCompile(`^-- OWO(?:[ \t].*)?\r?$`)
	readMarkerFile  = os.ReadFile
	lstatMarkerPath = os.Lstat
)

// EntryFile returns the entry file name for an extension type.
func EntryFile(extType ManifestType) (string, error) {
	switch extType {
	case TypeClient:
		return "index.js", nil
	case TypeServer:
		return "index.lua", nil
	default:
		return "", markerErr("unsupported extension type %q", extType)
	}
}

// CheckMarker checks the OWO marker in data for the extension type.
func CheckMarker(data []byte, extType ManifestType) error {
	if !utf8.Valid(data) {
		return markerErr("invalid UTF-8")
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(data) == 0 {
		return markerErr("empty entry file")
	}
	lineEnd := bytes.IndexByte(data, '\n')
	firstLine := data
	if lineEnd >= 0 {
		firstLine = data[:lineEnd]
	}
	var pattern *regexp.Regexp
	switch extType {
	case TypeClient:
		pattern = jsMarker
	case TypeServer:
		pattern = luaMarker
	default:
		return markerErr("unsupported extension type %q", extType)
	}
	if !pattern.MatchString(string(firstLine)) {
		return markerErr("first line must be an OWO marker")
	}
	return nil
}

// CheckExtensionMarker validates the entry file path and marker for an
// extension directory under uploadsRoot.
func CheckExtensionMarker(uploadsRoot, modulePath string, extType ManifestType) error {
	if err := layout.ValidateUploadsPath(modulePath); err != nil {
		return markerErr("%v", err)
	}
	entry, err := EntryFile(extType)
	if err != nil {
		return err
	}
	entryRel := modulePath + "/" + entry
	if extType == TypeServer {
		entryRel = modulePath + "/.meta/" + entry
	}
	full, info, err := checkNoSymlinkComponents(uploadsRoot, entryRel)
	if err != nil {
		return markerErr("%v", err)
	}
	if !info.Mode().IsRegular() {
		return markerErr("entry file must be a regular file")
	}
	data, err := readMarkerFile(full)
	if err != nil {
		return markerErr("read entry file: %v", err)
	}
	return CheckMarker(data, extType)
}

func checkNoSymlinkComponents(root, rel string) (string, os.FileInfo, error) {
	rootInfo, err := lstatMarkerPath(root)
	if err != nil {
		return "", nil, err
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 {
		// uploads root itself may be a symlink (existing deployments); only
		// components below the root are checked here.
		if _, err := os.Stat(root); err != nil {
			return "", nil, err
		}
	}
	current := root
	var info os.FileInfo
	for _, segment := range strings.Split(rel, "/") {
		current = filepath.Join(current, segment)
		info, err = lstatMarkerPath(current)
		if err != nil {
			return "", nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", nil, errors.New("symlink components are not allowed")
		}
	}
	return current, info, nil
}
