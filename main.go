package main

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

const version = "0.1.0"

type config struct {
	input       string
	inputDir    string
	outDir      string
	mode        string
	fps         float64
	seconds     float64
	frameStep   int
	count       int
	from        string
	to          string
	format      string
	quality     int
	prefix      string
	batchLayout string
	extensions  string
	recursive   bool
	keepGoing   bool
	overwrite   bool
	dryRun      bool
	ffmpegPath  string
	ffprobePath string
}

func main() {
	cfg, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}

	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func parseFlags(args []string) (config, error) {
	fs := flag.NewFlagSet("vid2frames", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), `vid2frames %s

Usage:
  vid2frames [options] input.mp4
  vid2frames [options] --input-dir videos --out frames

Modes:
  --mode fps            take N frames per second, set --fps
  --mode every-seconds  take one frame every N seconds, set --seconds
  --mode every-frame    take every Nth decoded frame, set --frame-step
  --mode count          take about N evenly spaced frames, set --count
  --mode all            export every decoded frame

Examples:
  vid2frames --mode fps --fps 1 --out frames input.mp4
  vid2frames --mode every-seconds --seconds 5 input.mp4
  vid2frames --mode every-frame --frame-step 10 input.mp4
  vid2frames --mode count --count 120 input.mp4
  vid2frames --input-dir videos --out frames --mode count --count 20
  vid2frames --input-dir videos --out frames --batch-layout flat --mode fps --fps 1

`, version)
		fs.PrintDefaults()
	}

	cfg := config{}
	fs.StringVar(&cfg.inputDir, "input-dir", "", "input directory for batch processing")
	fs.StringVar(&cfg.outDir, "out", "frames", "output directory")
	fs.StringVar(&cfg.mode, "mode", "fps", "fps, every-seconds, every-frame, count, all")
	fs.Float64Var(&cfg.fps, "fps", 1, "frames per second for fps mode")
	fs.Float64Var(&cfg.seconds, "seconds", 1, "seconds between frames for every-seconds mode")
	fs.IntVar(&cfg.frameStep, "frame-step", 1, "take every Nth decoded frame for every-frame mode")
	fs.IntVar(&cfg.count, "count", 0, "target frame count for count mode")
	fs.StringVar(&cfg.from, "from", "", "start time: seconds, 10s, mm:ss, or hh:mm:ss")
	fs.StringVar(&cfg.to, "to", "", "end time: seconds, 10s, mm:ss, or hh:mm:ss")
	fs.StringVar(&cfg.format, "format", "jpg", "jpg, png, or webp")
	fs.IntVar(&cfg.quality, "quality", 90, "image quality 1-100 for jpg/webp")
	fs.StringVar(&cfg.prefix, "prefix", "frame", "output filename prefix")
	fs.StringVar(&cfg.batchLayout, "batch-layout", "mirror", "batch output layout: mirror or flat")
	fs.StringVar(&cfg.extensions, "extensions", "mp4,mov,mkv,avi,webm,m4v,mpg,mpeg,wmv,flv,ts,m2ts", "comma-separated video extensions for --input-dir")
	fs.BoolVar(&cfg.recursive, "recursive", true, "scan --input-dir recursively")
	fs.BoolVar(&cfg.keepGoing, "keep-going", false, "continue batch processing after per-file errors")
	fs.BoolVar(&cfg.overwrite, "overwrite", false, "overwrite existing output files")
	fs.BoolVar(&cfg.dryRun, "dry-run", false, "print ffmpeg command without running it")
	fs.StringVar(&cfg.ffmpegPath, "ffmpeg", "", "path to ffmpeg binary")
	fs.StringVar(&cfg.ffprobePath, "ffprobe", "", "path to ffprobe binary")
	showVersion := fs.Bool("version", false, "print version")

	if err := fs.Parse(args); err != nil {
		return cfg, err
	}
	if *showVersion {
		fmt.Println(version)
		os.Exit(0)
	}
	if cfg.inputDir != "" {
		if fs.NArg() != 0 {
			fs.Usage()
			return cfg, errors.New("do not pass an input file when --input-dir is set")
		}
	} else {
		if fs.NArg() != 1 {
			fs.Usage()
			return cfg, errors.New("exactly one input video is required, or use --input-dir")
		}
		cfg.input = fs.Arg(0)
	}
	return cfg, validate(cfg)
}

func validate(cfg config) error {
	if cfg.input == "" && cfg.inputDir == "" {
		return errors.New("input video or --input-dir is required")
	}
	if cfg.input != "" && cfg.inputDir != "" {
		return errors.New("input video and --input-dir cannot be used together")
	}
	if cfg.outDir == "" {
		return errors.New("--out cannot be empty")
	}
	if cfg.inputDir != "" && len(parseExtensions(cfg.extensions)) == 0 {
		return errors.New("--extensions must contain at least one extension")
	}
	if cfg.batchLayout != "mirror" && cfg.batchLayout != "flat" {
		return errors.New("--batch-layout must be mirror or flat")
	}
	switch cfg.mode {
	case "fps":
		if cfg.fps <= 0 {
			return errors.New("--fps must be greater than 0")
		}
	case "every-seconds":
		if cfg.seconds <= 0 {
			return errors.New("--seconds must be greater than 0")
		}
	case "every-frame":
		if cfg.frameStep <= 0 {
			return errors.New("--frame-step must be greater than 0")
		}
	case "count":
		if cfg.count <= 0 {
			return errors.New("--count must be greater than 0")
		}
	case "all":
	default:
		return fmt.Errorf("unknown --mode %q", cfg.mode)
	}
	switch cfg.format {
	case "jpg", "jpeg", "png", "webp":
	default:
		return errors.New("--format must be jpg, png, or webp")
	}
	if cfg.quality < 1 || cfg.quality > 100 {
		return errors.New("--quality must be between 1 and 100")
	}
	if cfg.from != "" {
		if _, err := parseTime(cfg.from); err != nil {
			return fmt.Errorf("invalid --from: %w", err)
		}
	}
	if cfg.to != "" {
		if _, err := parseTime(cfg.to); err != nil {
			return fmt.Errorf("invalid --to: %w", err)
		}
	}
	return nil
}

func run(cfg config) error {
	if cfg.inputDir != "" {
		return runBatch(cfg)
	}
	return runOne(cfg)
}

func runBatch(cfg config) error {
	videos, err := collectVideos(cfg.inputDir, cfg.recursive, parseExtensions(cfg.extensions))
	if err != nil {
		return err
	}
	if len(videos) == 0 {
		return fmt.Errorf("no videos found in %s", cfg.inputDir)
	}

	fmt.Printf("Found %d video(s) in %s\n", len(videos), cfg.inputDir)
	var failures []string
	for index, video := range videos {
		rel, err := filepath.Rel(cfg.inputDir, video)
		if err != nil {
			rel = filepath.Base(video)
		}
		outDir := batchOutputDir(cfg.outDir, rel)
		jobPrefix := cfg.prefix
		if cfg.batchLayout == "flat" {
			outDir = cfg.outDir
			jobPrefix = flatBatchPrefix(cfg.prefix, rel)
		}

		job := cfg
		job.input = video
		job.inputDir = ""
		job.outDir = outDir
		job.prefix = jobPrefix

		fmt.Printf("[%d/%d] %s -> %s\n", index+1, len(videos), video, outputPattern(job))
		if err := runOne(job); err != nil {
			message := fmt.Sprintf("%s: %v", video, err)
			if !cfg.keepGoing {
				return errors.New(message)
			}
			fmt.Fprintln(os.Stderr, "error:", message)
			failures = append(failures, message)
		}
	}

	if len(failures) > 0 {
		return fmt.Errorf("batch finished with %d failed file(s)", len(failures))
	}
	return nil
}

func runOne(cfg config) error {
	ffmpeg, err := findTool("ffmpeg", cfg.ffmpegPath)
	if err != nil {
		return err
	}

	if !cfg.dryRun {
		if err := os.MkdirAll(cfg.outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory: %w", err)
		}
		// FFmpeg's image2 muxer overwrites frame files regardless of -n,
		// so guard against existing output here.
		if !cfg.overwrite {
			first := fmt.Sprintf(outputPattern(cfg), 1)
			if fileExists(first) {
				return fmt.Errorf("output %s already exists; use --overwrite", first)
			}
		}
	}

	filter, limit, err := buildVideoFilter(cfg)
	if err != nil {
		return err
	}

	args := []string{"-hide_banner"}
	if cfg.overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}
	if cfg.from != "" {
		args = append(args, "-ss", cfg.from)
	}
	if cfg.to != "" {
		args = append(args, "-to", cfg.to)
	}
	args = append(args, "-i", cfg.input)
	if filter != "" {
		args = append(args, "-vf", filter)
	}
	if cfg.mode == "every-frame" {
		args = append(args, "-vsync", "vfr")
	}
	if limit > 0 {
		args = append(args, "-frames:v", strconv.Itoa(limit))
	}
	args = append(args, imageQualityArgs(cfg)...)
	args = append(args, outputPattern(cfg))

	fmt.Println(shellCommand(ffmpeg, args))
	if cfg.dryRun {
		return nil
	}

	cmd := exec.Command(ffmpeg, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func buildVideoFilter(cfg config) (string, int, error) {
	switch cfg.mode {
	case "fps":
		return "fps=" + formatFloat(cfg.fps), 0, nil
	case "every-seconds":
		return "fps=1/" + formatFloat(cfg.seconds), 0, nil
	case "every-frame":
		return fmt.Sprintf("select=not(mod(n\\,%d))", cfg.frameStep), 0, nil
	case "count":
		duration, err := videoDuration(cfg)
		if err != nil {
			return "", 0, err
		}
		fps := float64(cfg.count) / duration
		return "fps=" + formatFloat(fps), cfg.count, nil
	case "all":
		return "", 0, nil
	default:
		return "", 0, fmt.Errorf("unknown mode %q", cfg.mode)
	}
}

func videoDuration(cfg config) (float64, error) {
	ffprobe, err := findTool("ffprobe", cfg.ffprobePath)
	if err != nil {
		return 0, err
	}

	args := []string{
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		cfg.input,
	}
	out, err := exec.Command(ffprobe, args...).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe duration failed: %w", err)
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("could not read video duration from ffprobe output %q", strings.TrimSpace(string(out)))
	}

	if cfg.from != "" || cfg.to != "" {
		start := 0.0
		end := duration
		if cfg.from != "" {
			start, err = parseTime(cfg.from)
			if err != nil {
				return 0, err
			}
		}
		if cfg.to != "" {
			end, err = parseTime(cfg.to)
			if err != nil {
				return 0, err
			}
		}
		duration = end - start
		if duration <= 0 {
			return 0, errors.New("--to must be greater than --from")
		}
	}

	return duration, nil
}

func imageQualityArgs(cfg config) []string {
	switch cfg.format {
	case "jpg", "jpeg":
		q := 31 - int(math.Round(float64(cfg.quality-1)*29.0/99.0))
		if q < 2 {
			q = 2
		}
		if q > 31 {
			q = 31
		}
		return []string{"-q:v", strconv.Itoa(q)}
	case "webp":
		// The default webp encoder in modern FFmpeg is libwebp_anim, which
		// folds every frame into a single animated file; force per-frame
		// encoding so the image2 muxer writes one file per frame.
		return []string{"-c:v", "libwebp", "-q:v", strconv.Itoa(cfg.quality)}
	default:
		return nil
	}
}

func outputPattern(cfg config) string {
	ext := cfg.format
	if ext == "jpeg" {
		ext = "jpg"
	}
	return filepath.Join(cfg.outDir, cfg.prefix+"_%06d."+ext)
}

func collectVideos(root string, recursive bool, extensions map[string]bool) ([]string, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("read --input-dir: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("--input-dir must be a directory: %s", root)
	}

	var videos []string
	if recursive {
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if hasVideoExt(path, extensions) {
				videos = append(videos, path)
			}
			return nil
		})
	} else {
		entries, readErr := os.ReadDir(root)
		if readErr != nil {
			return nil, fmt.Errorf("read --input-dir: %w", readErr)
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				path := filepath.Join(root, entry.Name())
				if hasVideoExt(path, extensions) {
					videos = append(videos, path)
				}
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("scan --input-dir: %w", err)
	}
	sort.Strings(videos)
	return videos, nil
}

func parseExtensions(value string) map[string]bool {
	extensions := make(map[string]bool)
	for _, part := range strings.Split(value, ",") {
		ext := strings.ToLower(strings.TrimSpace(part))
		ext = strings.TrimPrefix(ext, ".")
		if ext != "" {
			extensions[ext] = true
		}
	}
	return extensions
}

func hasVideoExt(path string, extensions map[string]bool) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	return extensions[ext]
}

func batchOutputDir(root, relVideoPath string) string {
	dir := filepath.Dir(relVideoPath)
	base := strings.TrimSuffix(filepath.Base(relVideoPath), filepath.Ext(relVideoPath))
	if dir == "." {
		return filepath.Join(root, base)
	}
	return filepath.Join(root, dir, base)
}

func flatBatchPrefix(prefix, relVideoPath string) string {
	name := sanitizePrefix(relVideoPath)
	if prefix == "" {
		return name
	}
	return prefix + "_" + name
}

func sanitizePrefix(value string) string {
	value = filepath.ToSlash(value)
	var builder strings.Builder
	lastUnderscore := false
	for _, r := range value {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
		if ok {
			builder.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			builder.WriteByte('_')
			lastUnderscore = true
		}
	}
	result := strings.Trim(builder.String(), "_")
	if result == "" {
		return "video"
	}
	return result
}

func findTool(name, explicit string) (string, error) {
	if explicit != "" {
		if fileExists(explicit) {
			return explicit, nil
		}
		return "", fmt.Errorf("%s not found at %s", name, explicit)
	}

	exeName := name
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	if self, err := os.Executable(); err == nil {
		base := filepath.Dir(self)
		candidates := []string{
			filepath.Join(base, "bin", exeName),
			filepath.Join(base, exeName),
		}
		for _, candidate := range candidates {
			if fileExists(candidate) {
				return candidate, nil
			}
		}
	}
	if path, err := exec.LookPath(exeName); err == nil {
		return path, nil
	}
	if runtime.GOOS == "darwin" {
		return "", fmt.Errorf("%s not found; install FFmpeg with: brew install ffmpeg, or pass --%s PATH", name, name)
	}
	return "", fmt.Errorf("%s not found; put it in ./bin next to vid2frames or install it in PATH", name)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func parseTime(value string) (float64, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, "s")
	if value == "" {
		return 0, errors.New("empty time")
	}
	if !strings.Contains(value, ":") {
		seconds, err := strconv.ParseFloat(value, 64)
		if err != nil || seconds < 0 {
			return 0, errors.New("expected seconds, mm:ss, or hh:mm:ss")
		}
		return seconds, nil
	}

	parts := strings.Split(value, ":")
	if len(parts) != 2 && len(parts) != 3 {
		return 0, errors.New("expected mm:ss or hh:mm:ss")
	}
	total := 0.0
	for _, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || n < 0 {
			return 0, errors.New("time contains invalid number")
		}
		total = total*60 + n
	}
	return total, nil
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func shellCommand(bin string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, quoteArg(bin))
	for _, arg := range args {
		parts = append(parts, quoteArg(arg))
	}
	return strings.Join(parts, " ")
}

func quoteArg(arg string) string {
	if arg == "" {
		return "''"
	}
	if strings.ContainsAny(arg, " \t\n\"'()\\,") {
		return "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return arg
}
