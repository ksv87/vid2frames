# vid2frames

[English](README.md) | **Русский**

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white)](go.mod)
[![Platforms](https://img.shields.io/badge/platforms-Windows%20%7C%20Linux%20%7C%20macOS-lightgrey)](#сборка-с-bundled-ffmpeg)

Небольшая CLI-утилита без зависимостей, которая извлекает кадры из видео через
FFmpeg. Укажите видео (или целое дерево папок с видео), выберите режим выборки —
и получите аккуратно именованные изображения.

## Возможности

- **Пять режимов извлечения** — по FPS, по интервалу времени, каждый N-й кадр,
  фиксированное количество равномерно распределённых кадров или каждый кадр.
- **Пакетная обработка** — рекурсивное сканирование дерева папок с повторением
  его структуры в выводе или с плоской раскладкой в одну папку без конфликтов
  имён.
- **Диапазоны времени** — извлечение только между `--from` и `--to`.
- **JPG / PNG / WEBP** на выходе с удобной шкалой качества 1–100.
- **Ноль Go-зависимостей** — бинарник собран только на стандартной библиотеке.
- **Сборки с bundled FFmpeg** — build-wrapper скачивает FFmpeg/FFprobe для
  Windows и Linux, конечному пользователю ничего ставить не нужно.
- **Режим dry-run** — печатает точную команду FFmpeg без запуска.

## Требования

- `ffmpeg` в рантайме; режиму `count` также нужен `ffprobe`.
- Держите их в `bin/` рядом с бинарником `vid2frames` (dist-раскладка делает
  это за вас) или установите в `PATH`.
- На macOS: `brew install ffmpeg`.

## Быстрый старт

```bash
# 1 кадр в секунду в ./frames (все значения по умолчанию)
vid2frames input.mp4

# ~30 равномерно распределённых превью
vid2frames --mode count --count 30 --out preview input.mp4

# Пакетно: каждое видео из videos/ с зеркалированием дерева в frames/
vid2frames --input-dir videos --out frames --mode count --count 20
```

## Использование

```bash
vid2frames [options] input.mp4
vid2frames [options] --input-dir videos --out frames
```

| Режим | Что делает | Ключевой флаг |
|---|---|---|
| `fps` | N кадров в секунду (по умолчанию `--fps 1`) | `--fps` |
| `every-seconds` | Один кадр каждые N секунд | `--seconds` |
| `every-frame` | Каждый N-й декодированный кадр | `--frame-step` |
| `count` | Примерно N равномерных кадров по видео или диапазону | `--count` |
| `all` | Каждый декодированный кадр | — |

Основные опции:

```text
--out frames          Папка вывода
--from 00:01:00       Необязательное время начала
--to 00:02:00         Необязательное время конца
--format jpg          jpg, png или webp
--quality 90          Качество jpg/webp, 1-100
--prefix frame        Префикс имени выходных файлов
--input-dir videos    Папка входных видео для batch-режима
--batch-layout mirror Раскладка batch-вывода: mirror или flat
--recursive true      Сканировать входную папку рекурсивно
--extensions LIST     Расширения видео для batch-режима
--keep-going          Продолжать batch после ошибок отдельных файлов
--overwrite           Перезаписывать существующие файлы
--dry-run             Печать команды ffmpeg без запуска
--ffmpeg PATH         Явный путь к ffmpeg
--ffprobe PATH        Явный путь к ffprobe
```

Полный справочник флагов, готовые сценарии и диагностика проблем — в
[руководстве пользователя](docs/user-guide.ru.md).

### Именование вывода

Одиночный файл:

```text
frames/frame_000001.jpg
frames/frame_000002.jpg
```

Batch с `--batch-layout mirror` по умолчанию (отдельная папка на каждое видео,
дерево входа повторяется):

```text
videos/cam1/day/a.mp4       -> frames/cam1/day/a/frame_000001.jpg
videos/cam2/session/c.mov   -> frames/cam2/session/c/frame_000001.jpg
```

Batch с `--batch-layout flat` (всё в одну папку, относительный путь видео
становится частью префикса):

```text
videos/cam1/day/a.mp4       -> frames/frame_cam1_day_a_mp4_000001.jpg
videos/cam2/session/c.mov   -> frames/frame_cam2_session_c_mov_000001.jpg
```

## Сборка с bundled FFmpeg

Build-wrapper скачивает FFmpeg/FFprobe под целевую платформу, кеширует архивы
в `.cache/ffmpeg/` и кладёт всё рядом с приложением:

```bash
# текущая платформа
go run ./tools/build

# кросс-сборки
go run ./tools/build --target-os windows --target-arch amd64
go run ./tools/build --target-os linux --target-arch amd64
go run ./tools/build --target-os darwin --target-arch arm64 --no-ffmpeg
```

Артефакты попадают в `dist/<os>-<arch>/`:

```text
dist/windows-amd64/
  vid2frames.exe
  bin/ffmpeg.exe
  bin/ffprobe.exe
```

Bundled-цели: `windows/amd64`, `windows/arm64`, `linux/amd64`, `linux/arm64`.
Сборки под macOS — только приложение; FFmpeg ставится через Homebrew.

Готовые бинарники FFmpeg/FFprobe скачиваются из последнего GPL-релиза
[BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds). Учтите: код
самого проекта под лицензией MIT, но bundled-бинарники FFmpeg — под GPL.
Помните об этом при распространении dist-пакетов.

## Сборка без bundled FFmpeg

```bash
go build -o vid2frames .

# обычные кросс-сборки
GOOS=windows GOARCH=amd64 go build -o dist/windows/vid2frames.exe .
GOOS=linux GOARCH=amd64 go build -o dist/linux/vid2frames .
GOOS=darwin GOARCH=arm64 go build -o dist/macos-arm64/vid2frames .
```

## Документация

| Язык | Markdown | PDF |
|---|---|---|
| English | [docs/user-guide.en.md](docs/user-guide.en.md) | [docs/vid2frames-user-guide.en.pdf](docs/vid2frames-user-guide.en.pdf) |
| Русский | [docs/user-guide.ru.md](docs/user-guide.ru.md) | [docs/vid2frames-user-guide.ru.pdf](docs/vid2frames-user-guide.ru.pdf) |

## Благодарности

- [FFmpeg](https://ffmpeg.org/) — движок, который выполняет всё реальное
  декодирование видео; эта утилита — лишь тонкая удобная обёртка вокруг него.
- [BtbN/FFmpeg-Builds](https://github.com/BtbN/FFmpeg-Builds) —
  качественные автоматизированные статические сборки FFmpeg, благодаря
  которым возможны dist-пакеты без установки чего-либо.

Огромное спасибо авторам и мейнтейнерам обоих проектов.

## Участие в разработке

Issues и pull requests приветствуются. Перед отправкой запустите
`go vet ./...` и убедитесь, что `go build ./...` проходит.

## Лицензия

Проект распространяется под лицензией MIT — подробности в файле
[LICENSE](LICENSE).
