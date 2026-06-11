# vid2frames — User Guide

**English** | [Русский](user-guide.ru.md) · [⬅ README](../README.md) · [PDF version](vid2frames-user-guide.en.pdf)

A detailed guide to extracting frames from video: FPS-based and time-based
modes, every Nth frame, a fixed number of frames, time ranges, formats,
quality, and building with bundled FFmpeg.

| | |
|---|---|
| **5 modes** | fps, every-seconds, every-frame, count, all |
| **3 formats** | JPG, PNG, WEBP |
| **2 platforms** | Windows and Linux with FFmpeg auto-download at build time |
| **0 runtime deps** | when using the dist package with `bin/ffmpeg` and `bin/ffprobe` |

> The commands below assume either a ready-made binary from the dist folder or
> a binary available in `PATH`.

## Table of contents

1. [What the tool does](#1-what-the-tool-does)
2. [Installation and dist layout](#2-installation-and-dist-layout)
3. [General syntax](#3-general-syntax)
4. [All extraction modes](#4-all-extraction-modes)
5. [Time ranges](#5-time-ranges)
6. [Formats and quality](#6-formats-and-quality)
7. [File names and directories](#7-file-names-and-directories)
8. [Batch processing](#8-batch-processing)
9. [Ready-made recipes](#9-ready-made-recipes)
10. [Building with FFmpeg auto-download](#10-building-with-ffmpeg-auto-download)
11. [macOS](#11-macos)
12. [Troubleshooting](#12-troubleshooting)
13. [Flag reference](#13-flag-reference)

## 1. What the tool does

`vid2frames` extracts images from a video file through FFmpeg. The tool
does not decode video itself: it builds a correct FFmpeg command, wires up the
filters, and takes care of the mode, quality, time ranges and output paths.

> **The core idea:** the user runs a single binary, while FFmpeg and FFprobe
> sit next to it in the `bin/` folder. That is why on Windows and Linux there
> is no need to install FFmpeg system-wide.

Five extraction variants are supported:

| Mode | When to use | Key flag |
|---|---|---|
| `fps` | You need a fixed number of frames per second. | `--fps` |
| `every-seconds` | You need a frame every N seconds. | `--seconds` |
| `every-frame` | You need every Nth decoded frame of the source video. | `--frame-step` |
| `count` | You need about N evenly spaced frames over the whole video or a range. | `--count` |
| `all` | You need every decoded frame dumped. | none |

## 2. Installation and dist layout

A ready-made build should look like this:

**Windows**

```text
dist/windows-amd64/
  vid2frames.exe
  bin/ffmpeg.exe
  bin/ffprobe.exe
```

**Linux**

```text
dist/linux-amd64/
  vid2frames
  bin/ffmpeg
  bin/ffprobe
```

At startup the tool looks for FFmpeg in this order:

1. A path passed explicitly via `--ffmpeg` or `--ffprobe`.
2. The `bin/` folder next to the `vid2frames` executable.
3. The same folder where `vid2frames` resides.
4. The system `PATH`.

> **Important:** the `count` mode uses `ffprobe`, because it needs to know the
> video duration to compute the sampling rate.

## 3. General syntax

```bash
# Basic form
vid2frames [options] input.mp4
```

The input video path is always the last positional argument. The default
output folder is `frames`. The default format is `jpg`. The default filename
prefix is `frame`.

```bash
# Minimal run
vid2frames input.mp4
```

This run uses the default mode `--mode fps --fps 1`, i.e. it extracts one
frame per second.

```bash
# Check the command without converting
vid2frames --mode count --count 30 --dry-run input.mp4
```

`--dry-run` prints the FFmpeg command but creates no frames. This is handy
for checking the filter, the range, and the paths.

## 4. All extraction modes

### 4.1 The fps mode

The `fps` mode takes a given number of frames per second. Good for previews,
analytics, datasets, timelapses, and quick samples.

```bash
vid2frames --mode fps --fps 1 --out frames input.mp4
```

| Value | Result |
|---|---|
| `--fps 1` | 1 frame every second. |
| `--fps 2` | 2 frames every second. |
| `--fps 0.5` | 1 frame every 2 seconds. |

### 4.2 The every-seconds mode

The `every-seconds` mode is convenient when you think in intervals rather
than frequency.

```bash
vid2frames --mode every-seconds --seconds 5 input.mp4
```

The command above takes one frame every 5 seconds. It is equivalent to
`--mode fps --fps 0.2`, but reads more naturally.

### 4.3 The every-frame mode

The `every-frame` mode picks every Nth decoded frame of the source video.
This differs from time-based sampling: with a 60 FPS source and
`--frame-step 10` you get roughly 6 frames per second. With a 25 FPS source
you get roughly 2.5 frames per second.

```bash
vid2frames --mode every-frame --frame-step 10 input.mp4
```

> **When to pick it:** when the frame index matters — e.g. for ML labeling,
> debugging video pipelines, or inspecting every Nth source frame.

### 4.4 The count mode

The `count` mode computes the sampling rate by itself so that the requested
number of images covers the whole video duration or the selected range.

```bash
vid2frames --mode count --count 120 input.mp4
```

If the video is 60 seconds long, the command above computes roughly `fps=2`
and caps the result at 120 frames. For a range, the duration is derived from
`--from` and `--to`.

```bash
vid2frames --mode count --count 20 --from 00:01:00 --to 00:02:00 input.mp4
```

> **Accuracy:** the mode aims for the requested number of frames, but the
> actual result depends on decoding, duration, the container, and FFmpeg
> behavior at the boundaries. The tool additionally sets `-frames:v` so the
> output never exceeds `--count`.

### 4.5 The all mode

The `all` mode exports every decoded frame. It is the heaviest mode in terms
of disk and time.

```bash
vid2frames --mode all --out all_frames input.mp4
```

For a long video this mode can create hundreds of thousands of files.
Estimate the FPS and duration beforehand.

## 5. Time ranges

The `--from` and `--to` flags limit the processed section of the video.
Accepted time formats:

| Format | Example | Meaning |
|---|---|---|
| seconds | `90` | 90 seconds |
| seconds with suffix | `10s` | 10 seconds |
| minutes:seconds | `01:30` | 1 minute 30 seconds |
| hours:minutes:seconds | `01:02:03` | 1 hour 2 minutes 3 seconds |

```bash
vid2frames --mode fps --fps 2 --from 00:01:00 --to 00:01:30 input.mp4
```

The command above takes 2 frames per second only between 1:00 and 1:30.

## 6. Formats and quality

The `--format` flag controls the image extension and codec.

| Format | When to use | Notes |
|---|---|---|
| `jpg` | Previews, datasets, lots of frames, saving space. | Lossy compression, controlled by `--quality`. |
| `png` | Lossless frames, UI screenshots, exact pixels. | Files are often larger; `--quality` does not apply. |
| `webp` | Compact frames for a web pipeline. | Compression controlled by `--quality`. |

```bash
vid2frames --mode count --count 50 --format jpg --quality 85 input.mp4
vid2frames --mode fps --fps 1 --format png input.mp4
vid2frames --mode every-seconds --seconds 10 --format webp --quality 80 input.mp4
```

For JPG the tool maps the friendly `1-100` scale onto FFmpeg's `-q:v` scale,
where a lower value means better quality. For WEBP the value is passed to
FFmpeg as the quality directly.

## 7. File names and directories

By default frames are written to the `frames` folder and named
`frame_000001.jpg`, `frame_000002.jpg`, and so on.

```bash
vid2frames --out preview --prefix shot --format png input.mp4
```

Result:

```text
preview/shot_000001.png
preview/shot_000002.png
preview/shot_000003.png
```

If files already exist, FFmpeg will not overwrite them without `--overwrite`.

```bash
vid2frames --mode count --count 10 --out frames --overwrite input.mp4
```

## 8. Batch processing

Batch mode is enabled by the `--input-dir` flag. Instead of a single video the
tool scans a folder, finds video files by extension, and applies the same
extraction mode to every file: `fps`, `every-seconds`, `every-frame`, `count`
or `all`.

```bash
# Mirror the folder tree
vid2frames --input-dir videos --out frames --mode count --count 20
```

The default is `--batch-layout mirror`. A separate folder is created for each
video, and the tree relative to `--input-dir` is reproduced inside `--out`.

```text
videos/cam1/day/a.mp4       -> frames/cam1/day/a/frame_000001.jpg
videos/cam1/day/b.mp4       -> frames/cam1/day/b/frame_000001.jpg
videos/cam2/session/c.mov   -> frames/cam2/session/c/frame_000001.jpg
```

### Flat output into one folder

If you want all frames in a single directory, use `--batch-layout flat`. In
this mode `--out` gets no subfolders: all frames are written straight into it,
and the relative path of the source video is added to the filename prefix.

```bash
# One output folder without name conflicts
vid2frames --input-dir videos --out frames --batch-layout flat --mode fps --fps 1
```

```text
videos/cam1/day/a.mp4       -> frames/frame_cam1_day_a_mp4_000001.jpg
videos/cam1/day/b.mp4       -> frames/frame_cam1_day_b_mp4_000001.jpg
videos/cam2/session/c.mov   -> frames/frame_cam2_session_c_mov_000001.jpg
```

> **Overwrite protection:** in flat mode the prefix includes the relative path
> and the extension of the source video. So files from different subfolders,
> as well as files like `a.mp4`/`a.mov`, get distinct names.

### Scan settings

| Flag | Description |
|---|---|
| `--recursive` | Scan the folder tree recursively. Enabled by default. For top level only, use `--recursive=false`. |
| `--extensions` | Comma-separated extension list. Default: `mp4,mov,mkv,avi,webm,m4v,mpg,mpeg,wmv,flv,ts,m2ts`. |
| `--keep-going` | Keep processing remaining files if one file fails. |
| `--batch-layout` | `mirror` to reproduce the tree, or `flat` for a single output folder. |

## 9. Ready-made recipes

**Make 30 evenly spaced previews of the whole video**

```bash
vid2frames --mode count --count 30 --out preview input.mp4
```

**Grab a frame every 10 seconds**

```bash
vid2frames --mode every-seconds --seconds 10 --out every10s input.mp4
```

**Dump every 25th frame**

```bash
vid2frames --mode every-frame --frame-step 25 --out every25frames input.mp4
```

**Take 2 frames per second from the first hour**

```bash
vid2frames --mode fps --fps 2 --from 0 --to 01:00:00 --out first_hour input.mp4
```

**Make PNG frames from a short range**

```bash
vid2frames --mode all --from 00:00:10 --to 00:00:15 --format png --out exact_frames input.mp4
```

**Check the FFmpeg command before running**

```bash
vid2frames --mode count --count 100 --format webp --quality 75 --dry-run input.mp4
```

## 10. Building with FFmpeg auto-download

The project ships a build wrapper, `tools/build`. It downloads FFmpeg/FFprobe
for the selected platform, places them in `dist/<os>-<arch>/bin/`, and builds
the application.

```bash
# Current platform
go run ./tools/build

# Windows x64
go run ./tools/build --target-os windows --target-arch amd64

# Linux x64
go run ./tools/build --target-os linux --target-arch amd64

# macOS (no bundled FFmpeg)
go run ./tools/build --target-os darwin --target-arch arm64 --no-ffmpeg
go run ./tools/build --target-os darwin --target-arch amd64 --no-ffmpeg
```

Supported bundled targets: `windows/amd64`, `windows/arm64`, `linux/amd64`,
`linux/arm64`.

Downloaded archives are cached in `.cache/ffmpeg/`. Rebuilding the same target
uses the cache and does not download the archive again.

> **Why not `GOOS=windows go run ./tools/build`:** that would make Go build
> the build wrapper itself for Windows and then try to run a Windows binary on
> Linux. That is why the target is set with the `--target-os` and
> `--target-arch` flags.

## 11. macOS

For macOS the build wrapper builds the application itself but does not
download bundled FFmpeg. This is intentional: on a Mac it is more reliable to
use FFmpeg from Homebrew.

```bash
# Apple Silicon build
go run ./tools/build --target-os darwin --target-arch arm64 --no-ffmpeg

# Intel Mac build
go run ./tools/build --target-os darwin --target-arch amd64 --no-ffmpeg
```

On the Mac itself, install FFmpeg before use:

```bash
brew install ffmpeg
```

After that `vid2frames` will find `ffmpeg` and `ffprobe` through the system
`PATH`. If FFmpeg is not found, the tool prints a hint with the Homebrew
command.

## 12. Troubleshooting

| Symptom | Cause | What to do |
|---|---|---|
| `ffmpeg not found` | No `bin/ffmpeg` next to the binary, and FFmpeg is not in PATH. | Use the dist build or pass `--ffmpeg PATH`. |
| `ffprobe not found` | The `count` mode is used but FFprobe is missing. | Put `ffprobe` into `bin/` or pass `--ffprobe PATH`. |
| Fewer frames than expected | Short range, container quirks, or video boundaries. | Check `--from`/`--to`, run with `--dry-run`. |
| Way too many files | `--mode all` was used or `--fps` is too high. | Use `count`, `every-seconds`, or limit the range. |
| Files are not overwritten | FFmpeg's safe mode `-n` is on by default. | Add `--overwrite`. |
| Windows build via `GOOS=windows go run` fails | A Windows build wrapper cannot run on Linux. | Use `go run ./tools/build --target-os windows --target-arch amd64`. |

## 13. Flag reference

| Flag | Default | Description |
|---|---|---|
| `input` | required | Path to the input video. |
| `--out` | `frames` | Output folder for frames. |
| `--mode` | `fps` | Mode: `fps`, `every-seconds`, `every-frame`, `count`, `all`. |
| `--fps` | `1` | Frames per second for the `fps` mode. |
| `--seconds` | `1` | Interval in seconds for the `every-seconds` mode. |
| `--frame-step` | `1` | Every Nth decoded frame for the `every-frame` mode. |
| `--count` | `0` | Target number of frames for the `count` mode. |
| `--from` | empty | Range start. |
| `--to` | empty | Range end. |
| `--format` | `jpg` | Image format: `jpg`, `png`, `webp`. |
| `--quality` | `90` | Quality for JPG/WEBP, scale 1-100. |
| `--prefix` | `frame` | Filename prefix. |
| `--input-dir` | empty | Source video folder for batch processing. |
| `--batch-layout` | `mirror` | Batch output layout: `mirror` or `flat`. |
| `--recursive` | `true` | Scan `--input-dir` recursively. |
| `--extensions` | video list | File extensions for batch processing. |
| `--keep-going` | `false` | Continue the batch after per-file errors. |
| `--overwrite` | `false` | Allow overwriting existing files. |
| `--dry-run` | `false` | Print the FFmpeg command without running it. |
| `--ffmpeg` | auto-detect | Explicit FFmpeg path. |
| `--ffprobe` | auto-detect | Explicit FFprobe path. |
| `--version` | `false` | Print the tool version. |
