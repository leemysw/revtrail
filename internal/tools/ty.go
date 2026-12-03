// INPUT: astral-sh/ty 的 GitHub Release（版本、平台资产与 sha256）。
// OUTPUT: TyDir / TyPath / TyExists、TyInstallCommand、InstallTy：下载、校验、解出 ty 并原子落盘。
// POS: 托管 Python 语言服务器 ty 的唯一安装处。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"revtrail/internal/shellpath"
)

// TyReleaseURL is where ty's releases are downloaded from; a test points it at
// its own server.
var TyReleaseURL = "https://github.com/astral-sh/ty/releases/download"

// TyDir contains only Revtrail's ty installation.
func TyDir() string            { return under("ty") }
func TyPath() string           { return under("ty", exe("ty")) }
func TyExists() bool           { return pathExists(TyDir()) }
func TyInstallCommand() string { return "uv tool install ty@" + tyVersion }

func tyAsset() (string, error) { return platformAsset("ty") }

// InstallTy downloads ty's release for this platform, checks it against the
// release's SHA-256 checksum, and stages it atomically before exposing it.
func InstallTy(ctx context.Context, dest string) error {
	if err := shellpath.Wait(ctx); err != nil {
		return err
	}
	if dest == "" {
		return errors.New("cannot locate the application data folder")
	}
	if _, err := os.Lstat(dest); err == nil {
		return errors.New("a ty installation already exists; remove it first")
	} else if !os.IsNotExist(err) {
		return err
	}
	asset, err := tyAsset()
	if err != nil {
		return err
	}
	url := TyReleaseURL + "/" + tyVersion + "/ty-" + asset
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
	binary, err := extractBinary(archive, asset, "ty", "ty")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".ty-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, exe("ty")), binary, 0700); err != nil {
		return err
	}
	return os.Rename(stage, dest)
}
