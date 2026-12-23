# Porting another game: the config

`awnes convert DATA -o game.nes --config game.json` takes any game in *Another World*'s format: a `MEMLIST.BIN`,
its banks, and parts numbered 16000 to 16015. What differs between games is in the config. The presets `demo`
and `full` are [`config/awdemo.json`](../config/awdemo.json) and [`config/awfull.json`](../config/awfull.json).

The cartridge holds 1 MB, and the engine sees the variables the original engine defines (keys, scroll, music).

Resources, variables and their values can be written as `17` or `"0x11"`. All keys are optional.

## The game

| Key | Default | |
|---|---|---|
| `parts` | *Another World*'s | `{"16001": [palettes, code, shapes, second shapes]}`: the resources of each part, `0` for no second shapes |
| `first_part` | the first in the data | where the game starts |
| `initial_vars` | none | `{"0x54": 129}`: variables the original engine sets before the first part |
| `strings` | none | JSON file with the texts, relative to the config |

## Buttons

| Key | Default | |
|---|---|---|
| `skip_parts` | none | `{"16001": 16002}`: holding Start in the first part goes to the second |
| `skip_intro` | none | `{"from": 16001, "to": 16002}`: the same for one part |
| `select_part` | none | the part Select goes to. *Another World* has its access codes in 16008 |

## Speed

| Key | Default | |
|---|---|---|
| `max_drops` | `2` | pictures dropped in a row, when the game is late, before one is shown anyway. More makes the game faster and less smooth; `0` drops none. See [perf-tuning.md](perf-tuning.md) |

`--bake all` on the command line draws shapes from ready-made scanlines, which is faster and takes more of the
cartridge. See [perf-baked-shapes.md](perf-baked-shapes.md).

## Sound

| Key | Default | |
|---|---|---|
| `sound_patches` | `false` | `true`: use the patches made by hand for *Another World*'s sounds. A file name, relative to the config: the game's own, see below. An effect without a patch becomes a single note worked out from its sample |
| `dpcm_sfx` | `false` | play some of *Another World*'s effects as samples |

### Your own patches

A JSON file with a patch for each sound resource that should have one:

```json
{
  "62": {"note": 25, "script": [["pulse", 67, 18, 15, -10, 15, 2], ["noise", 3, 14, 15, -14], ["wait", 5], ["triangle", 24, 12, 37]]},
  "47": {"note": 25, "layered": true, "script": [["triangle", 26, 3, 114], ["noise", 12, 4, 7, -28]]}
}
```

`note` is the frequency number (0-39) the game plays the sound with when it should sound as written; other numbers
move it up or down. A script runs until its last command, and only one runs at a time. A `layered` patch starts all
its voices at once and leaves a running script alone, which suits footsteps and knocks; it cannot `wait`.

| Command | Numbers, those in brackets can be left out |
|---|---|
| `wait` | frames |
| `triangle` | note, frames, slide |
| `pulse` | note, frames, volume, fade, [slide, duty 0-3, vibrato 0-3] |
| `noise` | period, frames, volume, fade, [slide, metallic 0-1, follow the note 0-1] |
| `triangle_slide` | slide |
| `pulse_slide` | slide, fade |
| `noise_slide` | slide, fade, [period, metallic]: `null` keeps what it is |
| `pulse_volume`, `noise_volume` | volume, fade |

- Frames are 1/60 s. Volume is 0 to 15, and is scaled by the volume the game asks for. The triangle has none.
- `fade` is added to the volume every frame, in sixteenths: -16 loses one step a frame.
- Notes are semitones above 55 Hz for `pulse` and above 27.5 Hz for `triangle`. `slide` is added to the voice's
  timer every frame, so positive goes down.
- A noise period of 0 hisses and 15 rumbles; its slide is in sixteenths of a period.

`pulse` is the channel the third voice of the music has: that voice is silent while an effect uses it.

## Colours

The converter plays the game to see which colours meet in a tile, and chooses the palettes from that.

| Key | Default | |
|---|---|---|
| `colour_plans` | `true` | choose colours for each palette of the game, rather than one set for each part |
| `profile_keys` | none | files with recorded input to play. Each VM tick is two bytes: the part less 16000, and the keys: 1 right, 2 left, 4 down, 8 up, 16 action, 32 the part starts here, 64 set `kill_vars` |
| `kill_vars` | none | `{"0x10": 5}`: variables that kill the player's character, to see those scenes too |
| `profile_seconds` | `400` | how long to play without recorded input |
| `profile_walkers`, `profile_demo3` | `true` | play *Another World*'s own rooms and demo recording |
| `colour_plan` | | an object with the keys below |

| Key in `colour_plan` | Default | |
|---|---|---|
| `palette` | darker | `"mesen"`: match colours to Mesen's palette |
| `merge` | `65` | colours without a place of their own that are this close share one; `0`: never |
| `power` | `1` | under 1, telling near shades apart matters more |
| `by_time` | `false` | plan the palettes that are shown longest first |
| `weight` | none | `{"10": 4}`: colours that count for more, such as the player character's |
| `part_weight` | none | `{"16004": {"10": 2}}`: the same for one part, in place of `weight` |
| `backdrop_parts` | none | parts whose backdrop colour need not be black. Good for wide, bright pictures; black shapes on them can turn grey |

*Beyond the Fissure* is a second game made this way: its own script writes the data and the config, and calls `awnes`.
