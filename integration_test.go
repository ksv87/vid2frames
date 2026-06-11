package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Integration tests require real ffmpeg/ffprobe binaries and are skipped when
// neither PATH nor dist/<os>-<arch>/bin provides them (e.g. macOS without
// `brew install ffmpeg`). A short synthetic video is generated with the lavfi
// testsrc source, so no media fixtures are checked in.

// testTools locates ffmpeg and ffprobe or skips the test.
func testTools(t *testing.T) (ffmpeg, ffprobe string) {
	t.Helper()
	ffmpeg, errA := exec.LookPath("ffmpeg")
	ffprobe, errB := exec.LookPath("ffprobe")
	if errA == nil && errB == nil {
		return ffmpeg, ffprobe
	}

	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	binDir := filepath.Join("dist", runtime.GOOS+"-"+runtime.GOARCH, "bin")
	ffmpeg = filepath.Join(binDir, "ffmpeg"+ext)
	ffprobe = filepath.Join(binDir, "ffprobe"+ext)
	if fileExists(ffmpeg) && fileExists(ffprobe) {
		abs := func(p string) string {
			a, err := filepath.Abs(p)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
		return abs(ffmpeg), abs(ffprobe)
	}

	t.Skip("ffmpeg/ffprobe not available; skipping integration test")
	return "", ""
}

// makeTestVideo renders a 4-second 10 fps clip (40 frames).
func makeTestVideo(t *testing.T, ffmpeg, dir string) string {
	t.Helper()
	out := filepath.Join(dir, "input.mp4")
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=4:size=128x72:rate=10",
		"-pix_fmt", "yuv420p", out)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate test video: %v\n%s", err, output)
	}
	return out
}

func countFrames(t *testing.T, dir, glob string) int {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, glob))
	if err != nil {
		t.Fatal(err)
	}
	return len(matches)
}

func integrationConfig(t *testing.T, ffmpeg, ffprobe string) config {
	t.Helper()
	dir := t.TempDir()
	cfg := validConfig()
	cfg.input = makeTestVideo(t, ffmpeg, dir)
	cfg.outDir = filepath.Join(dir, "frames")
	cfg.ffmpegPath = ffmpeg
	cfg.ffprobePath = ffprobe
	return cfg
}

// silenceStdout suppresses the ffmpeg command line that runOne prints.
func silenceStdout(t *testing.T, fn func() error) error {
	t.Helper()
	_, err := captureStdout(t, fn)
	return err
}

func expectFrames(t *testing.T, dir, glob string, min, max int) {
	t.Helper()
	got := countFrames(t, dir, glob)
	if got < min || got > max {
		t.Errorf("got %d frames matching %s in %s, want %d..%d", got, glob, dir, min, max)
	}
}

func TestIntegrationModeFPS(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "fps"
	cfg.fps = 2

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 7, 9)
	if !fileExists(filepath.Join(cfg.outDir, "frame_000001.jpg")) {
		t.Error("frame numbering must start at 000001")
	}
}

func TestIntegrationModeEverySeconds(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "every-seconds"
	cfg.seconds = 2

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 2, 3)
}

func TestIntegrationModeEveryFrame(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "every-frame"
	cfg.frameStep = 10

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 4, 5)
}

func TestIntegrationModeCount(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "count"
	cfg.count = 6

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 5, 6)
}

func TestIntegrationModeAll(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "all"

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 39, 41)
}

func TestIntegrationFormats(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	for _, format := range []string{"png", "webp", "jpeg"} {
		t.Run(format, func(t *testing.T) {
			cfg := integrationConfig(t, ffmpeg, ffprobe)
			cfg.mode = "every-seconds"
			cfg.seconds = 2
			cfg.format = format

			if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
				t.Fatal(err)
			}
			ext := format
			if ext == "jpeg" {
				ext = "jpg"
			}
			expectFrames(t, cfg.outDir, "frame_*."+ext, 2, 3)
		})
	}
}

func TestIntegrationFromTo(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "fps"
	cfg.fps = 1
	cfg.from = "1"
	cfg.to = "3"

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 2, 3)
}

func TestIntegrationCountWithRange(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "count"
	cfg.count = 4
	cfg.from = "1"
	cfg.to = "3"

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_*.jpg", 3, 4)

	cfg.from = "3"
	cfg.to = "1"
	cfg.outDir = filepath.Join(t.TempDir(), "frames")
	err := silenceStdout(t, func() error { return runOne(cfg) })
	if err == nil || !strings.Contains(err.Error(), "--to must be greater than --from") {
		t.Errorf("count mode with --to before --from must fail, got %v", err)
	}
}

func TestIntegrationVideoDuration(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)

	duration, err := videoDuration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if duration < 3.5 || duration > 4.5 {
		t.Errorf("duration = %v, want ~4", duration)
	}

	cfg.from = "1"
	cfg.to = "3"
	duration, err = videoDuration(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if duration < 1.9 || duration > 2.1 {
		t.Errorf("trimmed duration = %v, want ~2", duration)
	}
}

func TestIntegrationOverwrite(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.mode = "every-seconds"
	cfg.seconds = 2

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	// ffmpeg runs with -n: existing output must make the second run fail.
	if err := silenceStdout(t, func() error { return runOne(cfg) }); err == nil {
		t.Error("rerun without --overwrite must fail on existing files")
	}
	cfg.overwrite = true
	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Errorf("rerun with --overwrite: %v", err)
	}
}

func TestIntegrationDryRunWritesNothing(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := integrationConfig(t, ffmpeg, ffprobe)
	cfg.dryRun = true

	if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg.outDir); !os.IsNotExist(err) {
		t.Error("dry run must not create output")
	}
}

func batchTree(t *testing.T, ffmpeg string) (inputDir string) {
	t.Helper()
	inputDir = t.TempDir()
	video := makeTestVideo(t, ffmpeg, inputDir)
	if err := os.Rename(video, filepath.Join(inputDir, "a.mp4")); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(inputDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	video = makeTestVideo(t, ffmpeg, subDir)
	if err := os.Rename(video, filepath.Join(subDir, "b.mp4")); err != nil {
		t.Fatal(err)
	}
	return inputDir
}

func TestIntegrationBatchMirror(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := validConfig()
	cfg.input = ""
	cfg.inputDir = batchTree(t, ffmpeg)
	cfg.outDir = filepath.Join(t.TempDir(), "frames")
	cfg.mode = "every-seconds"
	cfg.seconds = 2
	cfg.ffmpegPath = ffmpeg
	cfg.ffprobePath = ffprobe
	cfg.recursive = true

	if err := silenceStdout(t, func() error { return run(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, filepath.Join(cfg.outDir, "a"), "frame_*.jpg", 2, 3)
	expectFrames(t, filepath.Join(cfg.outDir, "sub", "b"), "frame_*.jpg", 2, 3)
}

func TestIntegrationBatchFlat(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	cfg := validConfig()
	cfg.input = ""
	cfg.inputDir = batchTree(t, ffmpeg)
	cfg.outDir = filepath.Join(t.TempDir(), "frames")
	cfg.mode = "every-seconds"
	cfg.seconds = 2
	cfg.batchLayout = "flat"
	cfg.ffmpegPath = ffmpeg
	cfg.ffprobePath = ffprobe
	cfg.recursive = true

	if err := silenceStdout(t, func() error { return run(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, cfg.outDir, "frame_a_mp4_*.jpg", 2, 3)
	expectFrames(t, cfg.outDir, "frame_sub_b_mp4_*.jpg", 2, 3)
}

func TestIntegrationBatchKeepGoing(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	inputDir := batchTree(t, ffmpeg)
	// "0bad.mp4" sorts first, so without --keep-going nothing else runs.
	if err := os.WriteFile(filepath.Join(inputDir, "0bad.mp4"), []byte("not a video"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := validConfig()
	cfg.input = ""
	cfg.inputDir = inputDir
	cfg.mode = "every-seconds"
	cfg.seconds = 2
	cfg.ffmpegPath = ffmpeg
	cfg.ffprobePath = ffprobe
	cfg.recursive = true

	cfg.outDir = filepath.Join(t.TempDir(), "frames")
	err := silenceStdout(t, func() error { return run(cfg) })
	if err == nil {
		t.Fatal("batch with a corrupt video must fail without --keep-going")
	}
	if countFrames(t, filepath.Join(cfg.outDir, "a"), "frame_*.jpg") != 0 {
		t.Error("without --keep-going, later videos must not be processed")
	}

	cfg.keepGoing = true
	cfg.outDir = filepath.Join(t.TempDir(), "frames")
	stderr := os.Stderr
	devNull, openErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if openErr == nil {
		os.Stderr = devNull
	}
	err = silenceStdout(t, func() error { return run(cfg) })
	os.Stderr = stderr
	if openErr == nil {
		devNull.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "1 failed file(s)") {
		t.Fatalf("expected one failed file, got %v", err)
	}
	expectFrames(t, filepath.Join(cfg.outDir, "a"), "frame_*.jpg", 2, 3)
	expectFrames(t, filepath.Join(cfg.outDir, "sub", "b"), "frame_*.jpg", 2, 3)
}

func TestIntegrationQualityAffectsSize(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)

	sizeFor := func(quality int) int64 {
		cfg := integrationConfig(t, ffmpeg, ffprobe)
		cfg.mode = "count"
		cfg.count = 1
		cfg.quality = quality
		if err := silenceStdout(t, func() error { return runOne(cfg) }); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(cfg.outDir, "frame_000001.jpg"))
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}

	low, high := sizeFor(5), sizeFor(100)
	if low >= high {
		t.Errorf("quality 5 file (%d bytes) should be smaller than quality 100 file (%d bytes)", low, high)
	}
}

func TestIntegrationEndToEndCLI(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	dir := t.TempDir()
	input := makeTestVideo(t, ffmpeg, dir)
	outDir := filepath.Join(dir, "frames")

	cfg, err := parseFlags([]string{
		"--mode", "count", "--count", "3",
		"--out", outDir,
		"--ffmpeg", ffmpeg, "--ffprobe", ffprobe,
		input,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := silenceStdout(t, func() error { return run(cfg) }); err != nil {
		t.Fatal(err)
	}
	expectFrames(t, outDir, "frame_*.jpg", 2, 3)
}

func TestIntegrationCorruptInput(t *testing.T) {
	ffmpeg, ffprobe := testTools(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "broken.mp4")
	if err := os.WriteFile(input, []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := validConfig()
	cfg.input = input
	cfg.outDir = filepath.Join(dir, "frames")
	cfg.ffmpegPath = ffmpeg
	cfg.ffprobePath = ffprobe

	stderr := os.Stderr
	devNull, openErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if openErr == nil {
		os.Stderr = devNull
	}
	err := silenceStdout(t, func() error { return runOne(cfg) })
	os.Stderr = stderr
	if openErr == nil {
		devNull.Close()
	}
	if err == nil {
		t.Error("corrupt input must fail")
	}
}
