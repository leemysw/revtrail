// INPUT: appdir 的工具目录。
// OUTPUT: 工具版本号、InstallTimeout、Remove 与下载、校验、压缩包解包、路径等共用部分。
// POS: 托管工具的共用基础；具体工具在 ripgrep.go / gopls.go / ty.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package tools

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"revtrail/internal/appdir"
)

// Tools Revtrail installs itself, so a tool can be had from Settings without a
// package manager. Their copies live in the application data folder beside
// the language servers Revtrail installs, and the workspace is never written to.
// As with tsrs, $REVTRAIL_RG or $REVTRAIL_GOPLS comes first, then Revtrail's copy, then
// PATH: remove the copy to go back to your own.

// The versions Revtrail downloads. Bump one and the next installation takes it;
// an installed copy is left alone until it is removed and installed again.
const (
	ripgrepVersion = "15.2.0"
	goplsVersion   = "v0.24.0"
	tyVersion      = "1.0.0"
)

// downloadLimit keeps a download out of memory's way when a server answers
// with something other than a release. extractLimit caps extracted binaries.
// InstallTimeout is how long an installation may take: a download, or a
// build of gopls by the Go toolchain.
const InstallTimeout = 10 * time.Minute

const (
	downloadLimit = 64 << 20
	extractLimit  = 128 << 20
)

func dir() string {
	dir, err := appdir.ConfigPath("tools")
	if err != nil {
		return ""
	}
	return dir
}

// exe is name as this platform spells its executables.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func under(elem ...string) string {
	dir := dir()
	if dir == "" {
		return ""
	}
	return filepath.Join(append([]string{dir}, elem...)...)
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Lstat(path)
	return err == nil
}

func Remove(dir string) error {
	if dir == "" {
		return errors.New("cannot locate the application data folder")
	}
	return os.RemoveAll(dir)
}

func regularFile(path string) bool {
	if path == "" {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// fetch reads url, which may be a release or its checksum.
func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %s", short(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: %s", resp.Status)
	}
	b, err := readLimited(io.LimitReader(resp.Body, limit+1), limit)
	if err != nil {
		return nil, fmt.Errorf("download failed: %s", short(err))
	}
	if int64(len(b)) > limit {
		return nil, errors.New("the download is larger than expected")
	}
	return b, nil
}

// readLimited reads r, refusing an archive member larger than limit.
func readLimited(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("the download is larger than expected")
	}
	return b, nil
}

// platformAsset returns the release target suffix for this OS and architecture
// shared by Rust GitHub releases such as ripgrep and ty.
func platformAsset(toolName string) (string, error) {
	arch := map[string]string{
		"arm64": "aarch64",
		"amd64": "x86_64",
	}[runtime.GOARCH]
	switch runtime.GOOS {
	case "darwin":
		if arch != "" {
			return arch + "-apple-darwin.tar.gz", nil
		}
	case "linux":
		if arch != "" {
			// Static builds, which run on any distribution.
			return arch + "-unknown-linux-musl.tar.gz", nil
		}
	case "windows":
		if arch != "" {
			return arch + "-pc-windows-msvc.zip", nil
		}
	}
	return "", fmt.Errorf("no %s release for %s on %s", toolName, runtime.GOARCH, runtime.GOOS)
}

// extractBinary takes the named executable out of a .zip or .tar.gz release archive.
func extractBinary(archive []byte, asset, binName, toolName string) ([]byte, error) {
	want := exe(binName)
	if strings.HasSuffix(asset, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, errors.New("the download is not a ZIP archive")
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) != want {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return readLimited(rc, extractLimit)
		}
		return nil, fmt.Errorf("the download did not contain %s", toolName)
	}
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, errors.New("the download is not a compressed archive")
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errors.New("the download is not a tar archive")
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == want {
			return readLimited(tr, extractLimit)
		}
	}
	return nil, fmt.Errorf("the download did not contain %s", toolName)
}

// verifyChecksum compares a download with the release's "<sha256>  <name>"
// line, so a truncated or replaced download is not installed.
func verifyChecksum(data, sum []byte) error {
	fields := strings.Fields(string(sum))
	if len(fields) == 0 {
		return errors.New("the release had no checksum")
	}
	got := sha256.Sum256(data)
	if !strings.EqualFold(fields[0], hex.EncodeToString(got[:])) {
		return errors.New("the download did not match its checksum")
	}
	return nil
}

// short keeps an error one line long enough for a settings row.
func short(err error) string {
	s := err.Error()
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}
