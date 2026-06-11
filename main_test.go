package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Unit tests in this file must run on any platform without FFmpeg installed.

func TestParseTime(t *testing.T) {
	valid := []struct {
		in   string
		want float64
	}{
		{"10", 10},
		{"10s", 10},
		{"1.5", 1.5},
		{" 30 ", 30},
		{"01:30", 90},
		{"1:02:03", 3723},
		{"00:00:00.5", 0.5},
		{"0", 0},
	}
	for _, tc := range valid {
		got, err := parseTime(tc.in)
		if err != nil {
			t.Errorf("parseTime(%q): unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseTime(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}

	invalid := []string{"", "s", "-5", "1:2:3:4", "a:b", "1:-2", "abc"}
	for _, in := range invalid {
		if _, err := parseTime(in); err == nil {
			t.Errorf("parseTime(%q): expected error, got nil", in)
		}
	}
}

func TestParseExtensions(t *testing.T) {
	got := parseExtensions(" Mp4, .MOV ,,webm ")
	want := []string{"mp4", "mov", "webm"}
	if len(got) != len(want) {
		t.Fatalf("parseExtensions: got %v, want %v", got, want)
	}
	for _, ext := range want {
		if !got[ext] {
			t.Errorf("parseExtensions: missing %q in %v", ext, got)
		}
	}
	if len(parseExtensions("")) != 0 {
		t.Errorf("parseExtensions(\"\") should be empty")
	}
	if len(parseExtensions(" , . ,")) != 0 {
		t.Errorf("parseExtensions of separators only should be empty")
	}
}

func TestHasVideoExt(t *testing.T) {
	exts := parseExtensions("mp4,mov")
	cases := []struct {
		path string
		want bool
	}{
		{"a.mp4", true},
		{"A.MP4", true},
		{filepath.Join("dir", "b.MoV"), true},
		{"a.txt", false},
		{"noext", false},
		{"a.mp4.txt", false},
	}
	for _, tc := range cases {
		if got := hasVideoExt(tc.path, exts); got != tc.want {
			t.Errorf("hasVideoExt(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestSanitizePrefix(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"cam1/day/a.mp4", "cam1_day_a_mp4"},
		{filepath.FromSlash("sub/b.mov"), "sub_b_mov"},
		{"a  b", "a_b"},
		{"_x_", "x"},
		{"///...", "video"},
		{"", "video"},
		{"ok-name_1", "ok-name_1"},
	}
	for _, tc := range cases {
		if got := sanitizePrefix(tc.in); got != tc.want {
			t.Errorf("sanitizePrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFlatBatchPrefix(t *testing.T) {
	if got := flatBatchPrefix("frame", "sub/a.mp4"); got != "frame_sub_a_mp4" {
		t.Errorf("flatBatchPrefix = %q, want frame_sub_a_mp4", got)
	}
	if got := flatBatchPrefix("", "sub/a.mp4"); got != "sub_a_mp4" {
		t.Errorf("flatBatchPrefix with empty prefix = %q, want sub_a_mp4", got)
	}
}

func TestBatchOutputDir(t *testing.T) {
	if got := batchOutputDir("frames", "a.mp4"); got != filepath.Join("frames", "a") {
		t.Errorf("batchOutputDir = %q", got)
	}
	rel := filepath.Join("sub", "deep", "b.mov")
	want := filepath.Join("frames", "sub", "deep", "b")
	if got := batchOutputDir("frames", rel); got != want {
		t.Errorf("batchOutputDir(%q) = %q, want %q", rel, got, want)
	}
}

func TestOutputPattern(t *testing.T) {
	cfg := config{outDir: "out", prefix: "frame", format: "png"}
	if got := outputPattern(cfg); got != filepath.Join("out", "frame_%06d.png") {
		t.Errorf("outputPattern = %q", got)
	}
	cfg.format = "jpeg"
	if got := outputPattern(cfg); got != filepath.Join("out", "frame_%06d.jpg") {
		t.Errorf("outputPattern jpeg alias = %q, want .jpg", got)
	}
}

func TestImageQualityArgs(t *testing.T) {
	cases := []struct {
		format  string
		quality int
		want    []string
	}{
		{"jpg", 100, []string{"-q:v", "2"}},
		{"jpeg", 100, []string{"-q:v", "2"}},
		{"jpg", 1, []string{"-q:v", "31"}},
		{"jpg", 90, []string{"-q:v", "5"}},
		{"jpg", 50, []string{"-q:v", "17"}},
		{"webp", 77, []string{"-c:v", "libwebp", "-q:v", "77"}},
		{"png", 90, nil},
	}
	for _, tc := range cases {
		got := imageQualityArgs(config{format: tc.format, quality: tc.quality})
		if strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("imageQualityArgs(%s, %d) = %v, want %v", tc.format, tc.quality, got, tc.want)
		}
	}
}

func TestBuildVideoFilter(t *testing.T) {
	cases := []struct {
		cfg        config
		wantFilter string
		wantLimit  int
	}{
		{config{mode: "fps", fps: 2}, "fps=2", 0},
		{config{mode: "fps", fps: 0.5}, "fps=0.5", 0},
		{config{mode: "every-seconds", seconds: 2.5}, "fps=1/2.5", 0},
		{config{mode: "every-frame", frameStep: 10}, `select=not(mod(n\,10))`, 0},
		{config{mode: "all"}, "", 0},
	}
	for _, tc := range cases {
		filter, limit, err := buildVideoFilter(tc.cfg)
		if err != nil {
			t.Errorf("buildVideoFilter(%s): unexpected error: %v", tc.cfg.mode, err)
			continue
		}
		if filter != tc.wantFilter || limit != tc.wantLimit {
			t.Errorf("buildVideoFilter(%s) = (%q, %d), want (%q, %d)",
				tc.cfg.mode, filter, limit, tc.wantFilter, tc.wantLimit)
		}
	}

	if _, _, err := buildVideoFilter(config{mode: "bogus"}); err == nil {
		t.Error("buildVideoFilter(bogus): expected error")
	}

	// count mode needs ffprobe; a missing explicit path must fail cleanly.
	missing := filepath.Join(t.TempDir(), "no-ffprobe")
	if _, _, err := buildVideoFilter(config{mode: "count", count: 5, ffprobePath: missing}); err == nil {
		t.Error("buildVideoFilter(count) with missing ffprobe: expected error")
	}
}

func TestVideoDurationMissingFFprobe(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-ffprobe")
	if _, err := videoDuration(config{input: "in.mp4", ffprobePath: missing}); err == nil {
		t.Error("videoDuration with missing ffprobe: expected error")
	}
}

func validConfig() config {
	return config{
		input:       "in.mp4",
		outDir:      "frames",
		mode:        "fps",
		fps:         1,
		seconds:     1,
		frameStep:   1,
		format:      "jpg",
		quality:     90,
		prefix:      "frame",
		batchLayout: "mirror",
		extensions:  "mp4",
	}
}

func TestValidate(t *testing.T) {
	if err := validate(validConfig()); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*config)
	}{
		{"no input", func(c *config) { c.input = "" }},
		{"input and input-dir", func(c *config) { c.inputDir = "videos" }},
		{"empty out", func(c *config) { c.outDir = "" }},
		{"empty extensions for input-dir", func(c *config) { c.input = ""; c.inputDir = "v"; c.extensions = " , " }},
		{"bad batch layout", func(c *config) { c.batchLayout = "tree" }},
		{"fps <= 0", func(c *config) { c.fps = 0 }},
		{"seconds <= 0", func(c *config) { c.mode = "every-seconds"; c.seconds = 0 }},
		{"frame-step <= 0", func(c *config) { c.mode = "every-frame"; c.frameStep = 0 }},
		{"count <= 0", func(c *config) { c.mode = "count"; c.count = 0 }},
		{"unknown mode", func(c *config) { c.mode = "bogus" }},
		{"bad format", func(c *config) { c.format = "gif" }},
		{"quality too low", func(c *config) { c.quality = 0 }},
		{"quality too high", func(c *config) { c.quality = 101 }},
		{"bad from", func(c *config) { c.from = "abc" }},
		{"bad to", func(c *config) { c.to = "1:2:3:4" }},
	}
	for _, tc := range cases {
		cfg := validConfig()
		tc.mutate(&cfg)
		if err := validate(cfg); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	ok := []struct {
		name   string
		mutate func(*config)
	}{
		{"mode all", func(c *config) { c.mode = "all" }},
		{"mode count", func(c *config) { c.mode = "count"; c.count = 10 }},
		{"jpeg alias", func(c *config) { c.format = "jpeg" }},
		{"with from/to", func(c *config) { c.from = "10s"; c.to = "01:00" }},
		{"flat layout", func(c *config) { c.batchLayout = "flat" }},
	}
	for _, tc := range ok {
		cfg := validConfig()
		tc.mutate(&cfg)
		if err := validate(cfg); err != nil {
			t.Errorf("%s: unexpected error: %v", tc.name, err)
		}
	}
}

func TestParseFlags(t *testing.T) {
	cfg, err := parseFlags([]string{"in.mp4"})
	if err != nil {
		t.Fatalf("single input: unexpected error: %v", err)
	}
	if cfg.input != "in.mp4" || cfg.mode != "fps" || cfg.outDir != "frames" {
		t.Errorf("single input: unexpected defaults: %+v", cfg)
	}

	cfg, err = parseFlags([]string{"--input-dir", "videos", "--mode", "count", "--count", "5"})
	if err != nil {
		t.Fatalf("input-dir: unexpected error: %v", err)
	}
	if cfg.inputDir != "videos" || cfg.input != "" {
		t.Errorf("input-dir: unexpected config: %+v", cfg)
	}

	bad := [][]string{
		{},                            // no input
		{"a.mp4", "b.mp4"},            // two inputs
		{"--input-dir", "v", "a.mp4"}, // dir and positional
		{"--mode", "bogus", "a.mp4"},  // validate failure
		{"--quality", "200", "a.mp4"}, // validate failure
		{"--unknown-flag", "a.mp4"},   // flag parse failure
	}
	for _, args := range bad {
		if _, err := parseFlags(args); err == nil {
			t.Errorf("parseFlags(%v): expected error, got nil", args)
		}
	}
}

func TestCollectVideos(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.mp4"))
	mustWrite(t, filepath.Join(root, "b.txt"))
	mustWrite(t, filepath.Join(root, "sub", "c.MOV"))
	mustWrite(t, filepath.Join(root, "sub", "deep", "d.mp4"))

	exts := parseExtensions("mp4,mov")

	videos, err := collectVideos(root, true, exts)
	if err != nil {
		t.Fatalf("recursive: %v", err)
	}
	want := []string{
		filepath.Join(root, "a.mp4"),
		filepath.Join(root, "sub", "c.MOV"),
		filepath.Join(root, "sub", "deep", "d.mp4"),
	}
	if strings.Join(videos, "|") != strings.Join(want, "|") {
		t.Errorf("recursive: got %v, want %v", videos, want)
	}

	videos, err = collectVideos(root, false, exts)
	if err != nil {
		t.Fatalf("non-recursive: %v", err)
	}
	if len(videos) != 1 || videos[0] != filepath.Join(root, "a.mp4") {
		t.Errorf("non-recursive: got %v", videos)
	}

	if _, err := collectVideos(filepath.Join(root, "missing"), true, exts); err == nil {
		t.Error("missing root: expected error")
	}
	if _, err := collectVideos(filepath.Join(root, "a.mp4"), true, exts); err == nil {
		t.Error("root is a file: expected error")
	}
}

func TestFindTool(t *testing.T) {
	dir := t.TempDir()
	exeName := "ffmpeg"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}

	explicit := filepath.Join(dir, "custom-ffmpeg")
	mustWrite(t, explicit)
	got, err := findTool("ffmpeg", explicit)
	if err != nil || got != explicit {
		t.Errorf("explicit path: got (%q, %v)", got, err)
	}

	if _, err := findTool("ffmpeg", filepath.Join(dir, "missing")); err == nil {
		t.Error("explicit missing path: expected error")
	}

	t.Run("not found anywhere", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := findTool("ffmpeg", ""); err == nil {
			t.Skip("ffmpeg found next to the test binary; skipping")
		}
	})

	t.Run("found in PATH", func(t *testing.T) {
		pathDir := t.TempDir()
		fake := filepath.Join(pathDir, exeName)
		if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", pathDir)
		got, err := findTool("ffmpeg", "")
		if err != nil {
			t.Fatalf("PATH lookup: %v", err)
		}
		if filepath.Base(got) != exeName {
			t.Errorf("PATH lookup: got %q", got)
		}
	})

	t.Run("found next to executable", func(t *testing.T) {
		self, err := os.Executable()
		if err != nil {
			t.Skipf("os.Executable: %v", err)
		}
		binDir := filepath.Join(filepath.Dir(self), "bin")
		if err := os.MkdirAll(binDir, 0o755); err != nil {
			t.Skipf("cannot create %s: %v", binDir, err)
		}
		neighbor := filepath.Join(binDir, exeName)
		if err := os.WriteFile(neighbor, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Skipf("cannot write %s: %v", neighbor, err)
		}
		t.Cleanup(func() {
			os.Remove(neighbor)
			os.Remove(binDir)
		})
		t.Setenv("PATH", t.TempDir())
		got, err := findTool("ffmpeg", "")
		if err != nil {
			t.Fatalf("neighbor lookup: %v", err)
		}
		if got != neighbor {
			t.Errorf("neighbor lookup: got %q, want %q", got, neighbor)
		}
	})
}

func TestQuoteArgAndShellCommand(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"plain", "plain"},
		{"", "''"},
		{"a b", "'a b'"},
		{"a,b", "'a,b'"},
		{"it's", `'it'\''s'`},
	}
	for _, tc := range cases {
		if got := quoteArg(tc.in); got != tc.want {
			t.Errorf("quoteArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	got := shellCommand("ffmpeg", []string{"-i", "my video.mp4"})
	if got != "ffmpeg -i 'my video.mp4'" {
		t.Errorf("shellCommand = %q", got)
	}
}

func TestFormatFloat(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1, "1"},
		{0.5, "0.5"},
		{2.25, "2.25"},
	}
	for _, tc := range cases {
		if got := formatFloat(tc.in); got != tc.want {
			t.Errorf("formatFloat(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// fakeFFmpeg returns a path to an existing file that findTool accepts.
// Dry-run never executes it, so a plain file is enough on every platform.
func fakeFFmpeg(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ffmpeg")
	mustWrite(t, path)
	return path
}

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := fn()
	w.Close()
	os.Stdout = old
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), runErr
}

func TestRunOneDryRun(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "frames")
	cfg := validConfig()
	cfg.dryRun = true
	cfg.ffmpegPath = fakeFFmpeg(t)
	cfg.outDir = outDir
	cfg.from = "10s"
	cfg.to = "00:30"

	out, err := captureStdout(t, func() error { return runOne(cfg) })
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	for _, fragment := range []string{"-n", "-ss 10s", "-to 00:30", "-vf fps=1", "-q:v 5", "frame_%06d.jpg"} {
		if !strings.Contains(out, fragment) {
			t.Errorf("dry run output missing %q:\n%s", fragment, out)
		}
	}
	if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
		t.Error("dry run must not create the output directory")
	}

	cfg.overwrite = true
	cfg.mode = "every-frame"
	cfg.frameStep = 5
	out, err = captureStdout(t, func() error { return runOne(cfg) })
	if err != nil {
		t.Fatalf("dry run every-frame: %v", err)
	}
	for _, fragment := range []string{"-y", "-vsync vfr", `select=not(mod(n\,5))`} {
		if !strings.Contains(out, fragment) {
			t.Errorf("dry run every-frame output missing %q:\n%s", fragment, out)
		}
	}
}

func TestRunOneRefusesExistingOutput(t *testing.T) {
	outDir := t.TempDir()
	mustWrite(t, filepath.Join(outDir, "frame_000001.jpg"))

	cfg := validConfig()
	cfg.ffmpegPath = fakeFFmpeg(t)
	cfg.outDir = outDir

	err := runOne(cfg)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("expected 'already exists' error, got %v", err)
	}
}

func TestRunOneMissingFFmpeg(t *testing.T) {
	cfg := validConfig()
	cfg.ffmpegPath = filepath.Join(t.TempDir(), "missing")
	if err := runOne(cfg); err == nil {
		t.Error("expected error for missing ffmpeg")
	}
}

func TestRunBatchDryRun(t *testing.T) {
	inputDir := t.TempDir()
	mustWrite(t, filepath.Join(inputDir, "a.mp4"))
	mustWrite(t, filepath.Join(inputDir, "sub", "b.mp4"))
	mustWrite(t, filepath.Join(inputDir, "skip.txt"))

	cfg := validConfig()
	cfg.input = ""
	cfg.inputDir = inputDir
	cfg.outDir = filepath.Join(t.TempDir(), "frames")
	cfg.dryRun = true
	cfg.recursive = true
	cfg.ffmpegPath = fakeFFmpeg(t)

	out, err := captureStdout(t, func() error { return run(cfg) })
	if err != nil {
		t.Fatalf("batch mirror dry run: %v", err)
	}
	if !strings.Contains(out, "Found 2 video(s)") {
		t.Errorf("expected 2 videos found:\n%s", out)
	}
	for _, fragment := range []string{
		filepath.Join(cfg.outDir, "a", "frame_%06d.jpg"),
		filepath.Join(cfg.outDir, "sub", "b", "frame_%06d.jpg"),
	} {
		if !strings.Contains(out, fragment) {
			t.Errorf("mirror layout output missing %q:\n%s", fragment, out)
		}
	}

	cfg.batchLayout = "flat"
	out, err = captureStdout(t, func() error { return run(cfg) })
	if err != nil {
		t.Fatalf("batch flat dry run: %v", err)
	}
	for _, fragment := range []string{
		filepath.Join(cfg.outDir, "frame_a_mp4_%06d.jpg"),
		filepath.Join(cfg.outDir, "frame_sub_b_mp4_%06d.jpg"),
	} {
		if !strings.Contains(out, fragment) {
			t.Errorf("flat layout output missing %q:\n%s", fragment, out)
		}
	}
}

func TestRunBatchNoVideos(t *testing.T) {
	cfg := validConfig()
	cfg.input = ""
	cfg.inputDir = t.TempDir()
	if err := run(cfg); err == nil || !strings.Contains(err.Error(), "no videos found") {
		t.Errorf("expected 'no videos found' error, got %v", err)
	}
}

func TestRunBatchNonRecursive(t *testing.T) {
	inputDir := t.TempDir()
	mustWrite(t, filepath.Join(inputDir, "sub", "b.mp4"))

	cfg := validConfig()
	cfg.input = ""
	cfg.inputDir = inputDir
	cfg.recursive = false
	if err := run(cfg); err == nil || !strings.Contains(err.Error(), "no videos found") {
		t.Errorf("non-recursive must ignore subdirectories, got %v", err)
	}
}

func mustWrite(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}
