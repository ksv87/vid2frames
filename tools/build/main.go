package main

import (
	"archive/zip"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type ffmpegAsset struct {
	URL     string
	Kind    string
	BinPath string
	ExeExt  string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	var goos string
	var goarch string
	var noFFmpeg bool
	flag.StringVar(&goos, "target-os", envDefault("GOOS", runtime.GOOS), "target operating system: windows, linux, or darwin")
	flag.StringVar(&goarch, "target-arch", envDefault("GOARCH", runtime.GOARCH), "target architecture: amd64 or arm64")
	flag.BoolVar(&noFFmpeg, "no-ffmpeg", false, "build app only without downloading bundled FFmpeg")
	flag.Parse()

	target := goos + "-" + goarch

	distDir := filepath.Join("dist", target)
	if err := os.MkdirAll(distDir, 0o755); err != nil {
		return fmt.Errorf("create dist dir: %w", err)
	}

	if !noFFmpeg {
		asset, err := assetFor(goos, goarch)
		if err != nil {
			return err
		}

		binDir := filepath.Join(distDir, "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			return fmt.Errorf("create dist bin dir: %w", err)
		}

		cacheDir := filepath.Join(".cache", "ffmpeg")
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			return fmt.Errorf("create cache dir: %w", err)
		}

		archivePath := filepath.Join(cacheDir, filepath.Base(asset.URL))
		if _, err := os.Stat(archivePath); errors.Is(err, os.ErrNotExist) {
			fmt.Println("downloading", asset.URL)
			if err := download(asset.URL, archivePath); err != nil {
				return err
			}
		} else if err != nil {
			return fmt.Errorf("check cached ffmpeg archive: %w", err)
		} else {
			fmt.Println("using cached", archivePath)
		}

		fmt.Println("extracting ffmpeg/ffprobe")
		if err := extractTools(asset, archivePath, binDir); err != nil {
			return err
		}
	} else {
		fmt.Println("skipping bundled FFmpeg")
	}

	out := filepath.Join(distDir, binaryName(goos))
	args := []string{"build", "-o", out, "."}
	fmt.Println("go", strings.Join(args, " "))
	cmd := exec.Command("go", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go build failed: %w", err)
	}

	fmt.Println("built", distDir)
	return nil
}

func assetFor(goos, goarch string) (ffmpegAsset, error) {
	const base = "https://github.com/BtbN/FFmpeg-Builds/releases/latest/download/"

	switch goos + "/" + goarch {
	case "windows/amd64":
		return ffmpegAsset{URL: base + "ffmpeg-master-latest-win64-gpl.zip", Kind: "zip", BinPath: "bin/", ExeExt: ".exe"}, nil
	case "windows/arm64":
		return ffmpegAsset{URL: base + "ffmpeg-master-latest-winarm64-gpl.zip", Kind: "zip", BinPath: "bin/", ExeExt: ".exe"}, nil
	case "linux/amd64":
		return ffmpegAsset{URL: base + "ffmpeg-master-latest-linux64-gpl.tar.xz", Kind: "tar.xz", BinPath: "bin/"}, nil
	case "linux/arm64":
		return ffmpegAsset{URL: base + "ffmpeg-master-latest-linuxarm64-gpl.tar.xz", Kind: "tar.xz", BinPath: "bin/"}, nil
	case "darwin/amd64", "darwin/arm64":
		return ffmpegAsset{}, fmt.Errorf("bundled FFmpeg is not configured for %s/%s; use --no-ffmpeg and install FFmpeg with: brew install ffmpeg", goos, goarch)
	default:
		return ffmpegAsset{}, fmt.Errorf("unsupported target %s/%s; supported bundled targets: windows/linux amd64/arm64; darwin amd64/arm64 requires --no-ffmpeg", goos, goarch)
	}
}

func download(url, dst string) error {
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("create download file: %w", err)
	}
	defer out.Close()

	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download ffmpeg: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download ffmpeg: HTTP %s", resp.Status)
	}

	if _, err := io.Copy(out, resp.Body); err != nil {
		return fmt.Errorf("write download file: %w", err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close download file: %w", err)
	}
	return os.Rename(tmp, dst)
}

func extractTools(asset ffmpegAsset, archivePath, binDir string) error {
	switch asset.Kind {
	case "zip":
		return extractZipTools(asset, archivePath, binDir)
	case "tar.xz":
		return extractTarXZTools(asset, archivePath, binDir)
	default:
		return fmt.Errorf("unsupported archive kind %q", asset.Kind)
	}
}

func extractZipTools(asset ffmpegAsset, archivePath, binDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer reader.Close()

	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		name := tool + asset.ExeExt
		file := findZipFile(reader.File, asset.BinPath+name)
		if file == nil {
			return fmt.Errorf("%s not found in %s", name, archivePath)
		}
		if err := copyZipFile(file, filepath.Join(binDir, name), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func findZipFile(files []*zip.File, suffix string) *zip.File {
	for _, file := range files {
		if !file.FileInfo().IsDir() && strings.HasSuffix(filepath.ToSlash(file.Name), suffix) {
			return file
		}
	}
	return nil
}

func copyZipFile(file *zip.File, dst string, mode os.FileMode) error {
	in, err := file.Open()
	if err != nil {
		return fmt.Errorf("open zip member: %w", err)
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return out.Close()
}

func extractTarXZTools(asset ffmpegAsset, archivePath, binDir string) error {
	if _, err := exec.LookPath("tar"); err != nil {
		return errors.New("tar is required to extract .tar.xz FFmpeg archive on Linux")
	}

	tempDir, err := os.MkdirTemp("", "vid2frames-ffmpeg-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	cmd := exec.Command("tar", "-xJf", archivePath, "-C", tempDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("extract tar.xz: %w", err)
	}

	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		src, err := findFile(tempDir, asset.BinPath+tool)
		if err != nil {
			return err
		}
		if err := copyFile(src, filepath.Join(binDir, tool), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func findFile(root, suffix string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(filepath.ToSlash(path), suffix) {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if found == "" {
		return "", fmt.Errorf("%s not found in extracted archive", suffix)
	}
	return found, nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return out.Close()
}

func binaryName(goos string) string {
	if goos == "windows" {
		return "vid2frames.exe"
	}
	return "vid2frames"
}

func envDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
