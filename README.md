# another-nes-go

**The 1991 *Another World* (*Out Of This World*) running its original bytecode on the 1983 NES (MMC5) — packaged as a single, zero-dependency static Go binary.**

Open [index.html](index.html) for the interactive explainer website (with embedded demo & technical explainer videos, install guides, and NES architecture walkthrough) and [blog.html](blog.html) for the engineering deep dive and build log.

## Prebuilt Static Binaries (`release/`)

No Python, no `cc65`, no `make`, and no repository checkout required — the 6502 runtime and default `demo`/`full` configs are embedded right inside the binary:

| Platform | Binary |
|----------|--------|
| Linux (x86_64) | [`release/awnes-linux-amd64`](release/awnes-linux-amd64) |
| Linux (ARM64) | [`release/awnes-linux-arm64`](release/awnes-linux-arm64) |
| macOS (Apple Silicon) | [`release/awnes-darwin-arm64`](release/awnes-darwin-arm64) |
| macOS (Intel) | [`release/awnes-darwin-amd64`](release/awnes-darwin-amd64) |
| Windows (x86_64) | [`release/awnes-windows-amd64.exe`](release/awnes-windows-amd64.exe) |
| Checksums | [`release/SHA256SUMS.txt`](release/SHA256SUMS.txt) |

## Quick Start

### 1. Build the 1991 Demo ROM (`another.nes`, 256 KB)

Uses the official 1991 shareware DOS demo hosted on the [Internet Archive](https://archive.org/details/msdos_OOTWDEMO_shareware):

```bash
./awnes fetch-demo
./awnes convert data -o another.nes --config demo
```

### 2. Build the Full Game ROM (`another-full.nes`, 1 MB)

Requires [*Another World — 20th Anniversary Edition*](https://store.steampowered.com/app/233550/Another_World__20th_Anniversary_Edition/) installed via Steam (auto-detected on Linux, macOS, and Windows; or pass `--from "<install folder>"`):

```bash
./awnes fetch-full
./awnes convert data-full -o another-full.nes --config full
```

Both `fetch-demo` and `fetch-full` extract the in-game string table directly from your copy of the executable (`OOTWDEMO.EXE` / Amiga `another`) and write/merge `config/strings.json` automatically.

### 3. Play the ROM

Open `another.nes` or `another-full.nes` in an NTSC NES emulator with full MMC5 + CHR-RAM support:

- **Mesen 2** (recommended, verified)
- **FCEUX**

**Controls:** D-pad move/swim/crouch · **A** action/confirm · **B** jump/swim up · **Hold Start (3s)** skip intro · **Select** Access Code screen (full game).

To convert another game in the same format, see [docs/config.md](docs/config.md).

## Videos (`media/`)

- [`media/another-nes-explainer.mp4`](media/another-nes-explainer.mp4) — 2-minute technical explainer video
- [`media/another-intro.mp4`](media/another-intro.mp4) — Full NES intro recording with 2A03 + MMC5 audio

## Building from Source

```bash
go test ./...
make build        # builds gen/awnes
make release      # cross-compiles all 5 binaries into release/
make serve        # preview the explainer site locally at http://localhost:8080
```

## Legal

No copyrighted game data, text tables, or compiled `.nes` ROMs are committed to this repository. *Another World* / *Out Of This World* is © Éric Chahi / Delphine Software / Dotemu / Interplay. Build ROMs strictly for personal, non-commercial use from legally obtained copies.
