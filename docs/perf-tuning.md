# Performance Tuning Decisions & Knobs

Summary of experiments run across `perf-experiments` (`a5111a1`, `402cfd9`) and `perf-tune2` (`fc090e3`), using the demo ROM with `DEMO3.JOY` gameplay (Part 16002, 5–90s) and the intro (Part 16001, 20–60s).

## Current Configuration (`fc090e3`)

| Knob | Value | Location |
|---|---|---|
| `shadow_diff` | Enabled (PRG-RAM banks 4 & 5) | `src/util.s`, `internal/buildruntime/build.go`, `internal/nesconvert/rom.go` |
| `PACE_WAIT` | `1` | `src/defs.inc`, `src/util.s` |
| `MAX_DROPS` | `2` (was `15`) | `src/defs.inc` |
| `--window-row` (`WIN_ROW`) | `8` (default) | `awnes buildruntime --window-row N` |
| `CULL_W` | `0` (off) | `src/defs.inc`, `src/core.s` |

### Measured Impact vs Original Stock (`3f25b4f` → `402cfd9` → `fc090e3`)

| Stage | Gameplay shown/s | Gameplay vm/s | Intro shown/s | Intro vm/s |
|---|---|---|---|---|
| Stock (`MAX_DROPS=15`, no shadow, `PACE_WAIT=0`) | 4.81 | 12.63 | 10.85 | 22.95 |
| `MAX_DROPS=2` (`402cfd9`) | 5.23 (+8.7%) | 12.03 (−4.7%) | 11.41 (+5.2%) | 22.54 (−1.8%) |
| `shadow_diff` only (`PACE_WAIT=0`) | 5.35 (+11.2%) | 11.88 (−5.9%) | 13.39 (+23.4%) | 22.46 (−2.1%) |
| **`shadow_diff` + `PACE_WAIT=1` (`fc090e3`)** | **7.24 (+50.5%)** | **7.41 (−41.3%)** | **18.07 (+66.5%)** | **19.46 (−15.2%)** |

---

## Decisions & Rationale

1. **Rejected tiny-polygon culling (`CULL_W`)**
   - The 6502 spends ~40% of cycles waiting in `util_display_pace`, so it is **upload-bound**, not CPU-bound.
   - Dropping polygons with `bbw + bbh <= N` (up to `N=60`) only reduced total CPU cycles by `~0.05%` and had little effect on real upload work (`19.9 → 18.4` dirty chunks). Left off (`CULL_W = 0`).

2. **Adopted PRG-RAM shadow chunk diffing (`shadow_diff`) over finer chunk granularity**
   - Diagnostics showed **68% of marked 5-tile chunks in gameplay** (`DEMO3.JOY`) and **74% in the intro** were byte-for-byte unchanged compared to the hidden pattern table:
     - Gameplay (`DEMO3.JOY`): `26.0/48` marked (1.93 IRQ passes) vs **`8.2/48`** actual diff (0.65 pass).
     - Intro: `22.8/48` marked (1.69 IRQ passes) vs **`6.0/48`** actual diff (0.47 pass).
   - Finer chunk granularity (`c5 → c2 → c1`) only moves gameplay from `0.65 → 0.47 → 0.40` passes, whereas skipping unchanged 5-tile chunks saves **3× more upload time** (`1.93 → 0.65` passes).
   - Implemented using PRG-RAM banks 4 & 5 (NES 2.0 header byte 10 changed `0x09 → 0x0A` for 64 KB PRG-RAM), mapped at `$C000` only when `dpcm_active == 0`.
   - Generated `diff_row_0..11` (`$AE00..$BA00`) and `copy_full` (`$BA00`) live in `upload3.bin`, which had >4.5 KB free.
   - When `up_chunks` is completely cleared after filtering, `flip_pend = 1` is still set so a page already residing in the hidden pattern table is never dropped.
   - Measured result: real gameplay uploads dropped from **26.0 → 9.7 chunks/flip** (`1.93 → 0.72` IRQ passes, **0% wasted**).

3. **Kept default `--window-row 8` (`WIN_ROW=8`)**
   - Lowering `WIN_ROW` moves the 96 px window upward and starts the upload IRQ earlier (larger per-frame upload budget).
   - With `shadow_diff` enabled, average uploads already fit in a single NES frame, so `WIN_ROW=8` beat `2/4/6` on the intro (`13.39` vs `11.20–11.66` shown/s) while keeping the viewport centered.

4. **Set `MAX_DROPS = 2` and `PACE_WAIT = 1`**
   - `MAX_DROPS` alone trades displayed FPS against VM speed; values `>= 4` behave identically to `15`.
   - `PACE_WAIT=1` waits 1 NMI for an in-flight upload to complete before dropping the frame. Paired with `shadow_diff`, it raises displayed FPS sharply (Gameplay `5.35 → 7.24/s`, Intro `13.39 → 18.07/s`), showing **97.7%** of gameplay VM ticks and **92.9%** of intro VM ticks.
   - For **full original game speed** instead of maximum displayed FPS, set `PACE_WAIT = 0`.

---

## Tunable Knobs Reference

### `MAX_DROPS` (`src/defs.inc`)
Max consecutive frames `util_display_pace` may drop before forcing one to display.

| `MAX_DROPS` (no shadow, `PW=0`) | Gameplay shown/s | Gameplay vm/s | Intro shown/s | Intro vm/s |
|---|---|---|---|---|
| `0` (never drop) | 8.21 | 8.21 | 19.73 | 19.73 |
| `1` | 5.90 | 10.97 | 11.10 | 21.76 |
| **`2` (current)** | **5.23** | **12.03** | **11.41** | **22.54** |
| `4` | 4.87 | 12.57 | 11.24 | 22.95 |
| `15` (original) | 4.81 | 12.63 | 10.85 | 22.95 |
| `40` | 4.80 | 12.63 | 10.85 | 22.95 |

### `PACE_WAIT` (`src/defs.inc`, `src/util.s`)
NMIs to wait for an in-flight upload before dropping a frame.

| `PACE_WAIT` (with `shadow_diff`, `WIN_ROW=8`, `MAX_DROPS=2`) | Gameplay shown/s | Gameplay vm/s | Intro shown/s | Intro vm/s |
|---|---|---|---|---|
| `0` (full game speed) | 5.35 | 11.88 | 13.39 | 22.46 |
| **`1` (current, best overall)** | **7.24** | **7.41** | **18.07** | **19.46** |
| `2` | 7.05 | 7.07 | 18.32 | 19.17 |
| `3` | 7.24 | 7.27 | 18.46 | 18.61 |

### `--window-row` (`awnes buildruntime --window-row N`)
Tile row (`2..14`) where the 96 px viewport starts. Lower values increase IRQ upload budget but shift the image higher.

| `WIN_ROW` (`shadow_diff`, `MAX_DROPS=2`, `PACE_WAIT=0`) | Gameplay shown/s | Gameplay vm/s | Intro shown/s | Intro vm/s |
|---|---|---|---|---|
| `2` | 5.43 | 11.88 | 11.20 | 22.49 |
| `4` | 5.41 | 11.85 | 11.61 | 22.49 |
| `6` | 5.38 | 11.88 | 11.66 | 22.51 |
| **`8` (default)** | **5.35** | **11.88** | **13.39** | **22.46** |

### `CULL_W` (`src/defs.inc`, `src/core.s`)
Experimental switch to skip polygons with `bbw + bbh <= CULL_W` (in 320×200 units). `0` = disabled (default).

### `PACEOFF` (`harness/run.c`, `harness/prof.c`)
Environment variable setting RAM byte `pace_off` (`$0724`) to `1` to bypass display pacing in headless tests.

---

## Build & Profiling Gotchas

- **Copy embedded runtime binaries after rebuilding:**
  ```sh
  ./gen/awnes buildruntime
  cp runtime/util.bin runtime/fixed.bin runtime/upload?.bin internal/nesruntime/
  make build
  ```
  `awnes convert` embeds `internal/nesruntime/*.bin`, so skipping the copy silently builds ROMs with the old runtime.
- **Bank space:**
  - `FIXED` (`$E000-$FFF9`) has **0 bytes** trailing free space.
  - `UTIL` (`$8000-$9FFF`) is nearly full after `util_shadow_filter` + `PACE_WAIT`. Put any new helper routines in `upload3.bin` (`$A000-$BFFF`), which still has free space after `copy_full` (`$BA00`).
- **PRG-RAM bank `$C000` sharing:**
  - `util_shadow_filter` maps shadow banks 4 & 5 at `$C000` (`MMC5_BANKC`), which is reserved for DPCM hero SFX. It skips diffing whenever `dpcm_active != 0`.
- **Counting real flips:**
  - Use `play.c`'s `frames` counter (`inc frames` happens on every `flip_pend` inside `nmi`).
  - `harness/upl.c` triggers on `up_state` transitioning `0 → 1`, which **double-counts** because `up_state` can briefly hit `0` inside the IRQ before `@more` restores it to `1`.
