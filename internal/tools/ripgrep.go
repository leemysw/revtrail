// INPUT: ripgrep 的 GitHub Release（版本、平台资产与 sha256）。
// OUTPUT: RipgrepDir / RipgrepPath / RipgrepExists、InstallRipgrep：下载、校验、解出 rg 并原子落盘。
// POS: 托管 ripgrep 的唯一安装处。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"revtrail/internal/shellpath"
)

// RipgrepReleaseURL is where ripgrep's releases are downloaded from; a
// test points it at its own server.
var RipgrepReleaseURL = "https://github.com/BurntSushi/ripgrep/releases/download"

// RipgrepDir contains only Revtrail's ripgrep installation.
func RipgrepDir() string  { return under("ripgrep") }
func RipgrepPath() string { return under("ripgrep", exe("rg")) }
func RipgrepExists() bool { return pathExists(RipgrepDir()) }

func ripgrepAsset() (string, error) { return platformAsset("ripgrep") }

// InstallRipgrep downloads ripgrep's release for this platform, checks it
// against the release's checksum, and stages it before it is exposed.
func InstallRipgrep(ctx context.Context, dest string) error {
	if err := shellpath.Wait(ctx); err != nil {
		return err
	}
	if dest == "" {
		return errors.New("cannot locate the application data folder")
	}
	if _, err := os.Lstat(dest); err == nil {
		return errors.New("a ripgrep installation already exists; remove it first")
	} else if !os.IsNotExist(err) {
		return err
	}
	asset, err := ripgrepAsset()
	if err != nil {
		return err
	}
	url := RipgrepReleaseURL + "/" + ripgrepVersion + "/ripgrep-" + ripgrepVersion + "-" + asset
	archive, err := fetch(ctx, url, downloadLimit)
	if err != nil {
		return err
	}
	sum, err := fetch(ctx, url+".sha256", 4096)
	if err != nil {
		return err
	}
	if err := verifyChecksum(archive, sum); err != nil {
		return err
	}
	binary, err := extractBinary(archive, asset, "rg", "ripgrep")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".ripgrep-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, exe("rg")), binary, 0700); err != nil {
		return err
	}
	return os.Rename(stage, dest)
}
