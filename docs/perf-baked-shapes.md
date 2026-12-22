# Prototype: baked shapes and a leaner runtime

Branch `perf/baked-shapes`. A prototype, not meant to become the default as it
stands: baking is **off unless asked for** with `--bake`.

```sh
./awnes convert data-full -o another-full.nes --config full --bake all
```

| `--bake` | What it does | Pictures |
|---|---|---|
| `off` (default) | Runtime changes only | Same as `main` |
| `exact` | Bakes only shapes drawn at fixed positions | Same as `main` |
| `shapes` | Also bakes shapes that move | Edges can shift by about 1 px |
| `all` | `shapes`, plus merging runs of fixed draws into one | As `shapes` |

"Same as `main`" is apart from the `get_pc` bug below.

## Numbers

Average frames shown per second, and in brackets the seconds spent at 4 FPS or
less. Water is part 16002, the intro part 16001.

| | `main` | `off` | `exact` | `all` |
|---|---|---|---|---|
| Demo, water | 7.73 (29) | 8.10 (23) | 8.66 (14) | **10.94 (0)** |
| Demo, intro | 13.09 (12) | 13.03 (13) | 13.86 (8) | **14.34 (7)** |
| Full game, water | 7.13 (23) | 7.77 (23) | 8.38 (14) | **9.53 (4)** |
| Full game, intro | 9.77 (15) | 11.76 (10) | 12.42 (8) | **12.64 (5)** |

Water is capped near 12.6 FPS by the game's own tick rate, so 2x the shown FPS
is out of reach there. CPU work per tick in the demo's water fell from about
149k to 96k cycles with `all` (measured shortly before the final tweaks).

ROM space (8 KB banks used, and file size):

| | `main` | `off` | `exact` | `all` |
|---|---|---|---|---|
| Demo | 256 KB | 33, 512 KB | 43, 512 KB | 46, 512 KB |
| Full game | 102, 1 MB | 103, 1 MB | 128, 1 MB | 128, 1 MB |

How it was measured: the repository's `agnes`-based harness, scripted input,
14,000 frames for water and 7,000 for the intro. Not measured in Mesen or on a
console. Parts 16003-16007 were checked for correct pictures, not benchmarked.

## What changed

1. **Baked shapes** (`internal/bake`, `src/ext.s`). The converter rasterises
   shapes into scanline segments. Links to them, and some of the baked data,
   reuse the bytes of polygons nothing reads any more. The biggest gain.
2. **Interpreter** (`src/core.s`). Direct dispatch and operand reads.
3. **Shadow diff** (`src/up3.s`). Tracks stale chunks per pattern table. Small.
4. **Merged fixed draws**. No measurable gain over baking alone; a candidate
   to drop.
5. **Page copies**. Only the tile columns drawn on since the last copy. Small:
   3 and 5 together gave about 0.1 FPS.

## Checks

- `off` and `exact`: 0 differing pixels or tile palettes in every compared
  frame, demo (parts 1-2) and full game (parts 1-7), against `main` with the
  `get_pc` fix for parts 3-7.
- `all`: 0.1-0.4% of pixels differ on average, 0.8% in part 3; worst frame 2.5%.
- `all`: the pattern table on screen matched its page at every flip checked.

## Bug found in `main`

`get_pc` masks the high byte of `ip` with `$1F`. When an instruction ends right
at a bank boundary, `ip` is at `$A0xx` and the saved script position comes out
8 KB too low. It changes how part 16003 plays. Fixed here, and worth taking on
its own: `and #$3F`, `clc`, `adc tmp1` instead of `and #$1F`, `ora tmp1`.

## Known limits

- The full game has no banks left with baking on: 1,890 of 4,077 shapes fit,
  chosen by how often they are drawn and how much work they save.
- The demo ROM doubles in size even with `off`: the new code bank makes 33
  banks, and 32 fit in 256 KB.
