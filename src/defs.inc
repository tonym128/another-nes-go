; awnes runtime: hardware constants, zero page and RAM layout.

PPUCTRL   = $2000
PPUMASK   = $2001
PPUSTATUS = $2002
PPUSCROLL = $2005
PPUADDR   = $2006
PPUDATA   = $2007
JOY1      = $4016

MMC5_PRGMODE = $5100
MMC5_CHRMODE = $5101
MMC5_RAMP1   = $5102
MMC5_RAMP2   = $5103
MMC5_EXMODE  = $5104
MMC5_NTMAP   = $5105
MMC5_BANK6   = $5113
MMC5_BANK8   = $5114
MMC5_BANKA   = $5115
MMC5_BANKC   = $5116
MMC5_BANKE   = $5117
MMC5_CHR7    = $5127
MMC5_IRQLINE = $5203
EXRAM        = $5C00   ; MMC5 ExRAM: extended attributes (palette << 6 | 4 KB CHR bank)
MMC5_IRQST   = $5204

; ROM layout (8 KB banks): 0 util, 1-4 upload code, 5 directory,
; 6 extension code, 7..size-2 game data & DPCM banks (up to 121 banks = 1 MB MMC5 ROM), last bank fixed runtime.
; MMC5_BANKC ($C000-$DFFF) is reserved exclusively for 2A03 DPCM sample playback.
UTIL_BANK   = 0        ; util code, runs at $8000
UPLOAD_BANK = 1        ; 4 banks of generated upload code, run at $A000
DIR_BANK    = 5        ; directory written by the converter, read at $A000
EXT_BANK    = 6        ; baked-shape renderer, runs at $8000 (ext.s)
ROM         = $80      ; MMC5 bank register: ROM, not RAM
UTIL_A      = $2000    ; util bank data seen at $A000 (rasteriser maps it there)

; Screen: the VM's 320x200 pages are drawn at 160x96 in 4 colours.
SCR_W     = 160
SCR_H     = 96
TILES_W   = 20
.include "gen/up3.inc"    ; DIFF_PAGE, DIFF_COPY
.include "gen/window.inc" ; WIN_ROW, WIN_COL, IRQ_LINE, UP_ROWS (tools/build_runtime.py)
.include "gen/skipdefs.inc" ; SKIP_FRAMES, SKIP_TILES, SKIP_NSPR, SKIP_DIGIT, SKIP_DSPR
BORDER_TILE = 254
TILEPAL   = $6F00      ; per page: 240-byte tile palette map after the planes
SUB_TILE  = 240        ; subtitle glyph-pair tiles 240-247, sprite pattern table ($1000)
SUB_MAX   = 16         ; longest text shown as a subtitle (2 characters per sprite)
; page 0 never holds deferred records, so its bank's $7000-$72FF holds
; the two OAM pages ($7000, $7100) and the subtitle tiles ($7200)
OAM_A     = $70
SUB_TILES = $7200
; and the hold-Start-to-skip countdown's own OAM page ($7300): its sprites use
; tiles 240-253 of the $0000 pattern table, written once at power-on
SKIP_OAM  = $73
SKIP_TILE = 240
JOY_START  = $10       ; Start in the joy byte (bit-reversed pad, see read_input)
JOY_SELECT = $20       ; Select: go to DIR_SELPART (Another World's access-code screen)

; Directory (bank DIR_BANK at $A000), written by the converter
DIR_MAGIC     = $A000  ; "AWNS"
DIR_FIRSTPART = $A004  ; part index (part number - 16000)
DIR_NINIT     = $A005  ; count of initial variables
DIR_INIT      = $A006  ; address of (var, lo, hi) triples
DIR_STRCOUNT  = $A008  ; number of strings
DIR_STRTAB    = $A00A  ; address of (idlo, idhi, addrlo, addrhi) entries, sorted
DIR_MUSIC     = $A00C  ; address of (reslo, reshi, bank) music entries, $FFFF ends
DIR_SKIP      = $A00E  ; hold Start to skip: part index it works in, part it goes to ($FF none)
DIR_PARTS     = $A010  ; 16 entries of 8 bytes:
;  +0 code bank, +1 cinematic poly bank, +2 video2 poly bank, +3 pal bank (0 = absent)
;  +4,+5 palette block address in pal bank ($A000-$BFFF)
;  +6,+7 bitmap list address in DIR_BANK ((resource, bank) pairs, $FF ends)
DIR_SFX       = $A090  ; address of (res, note0+32, dur, sweep, flags) SFX table, $FF ends
DIR_SKIPTAB   = $A092  ; 16 bytes: per-part hold-Start skip target ($FF none)
DIR_SELPART   = $A0A4  ; part index Select goes to ($FF none)
DIR_MAXDROPS  = $A0A5  ; frames dropped in a row before one is shown anyway
DIR_DPCM      = $A0A2  ; address of (res, bank, addr64, len16, rate_flags) DPCM table, $FF ends

; VM variables the engine itself writes
VAR_RANDOM   = $3C
VAR_UPDOWN   = $E5
VAR_COUNTER  = $F7
VAR_SCROLL_Y = $F9
VAR_ACTION   = $FA
VAR_JUMPDOWN = $FB
VAR_LEFTRIGHT = $FC
VAR_POSMASK  = $FD
VAR_ACTMASK  = $FE
VAR_PAUSE    = $FF
VAR_MUSICMARK = $F4

; ---------------------------------------------------------------- zero page
.segment "ZEROPAGE"
tmp0:      .res 1
tmp1:      .res 1
tmp2:      .res 1
tmp3:      .res 1
tmp4:      .res 1
tmp5:      .res 1
tmp6:      .res 1
tmp7:      .res 1
ptr0:      .res 2
ptr1:      .res 2
sh6:       .res 1      ; shadows of the MMC5 bank registers
sh8:       .res 1
shA:       .res 1
shC:       .res 1
nmi_count: .res 1
up_state:  .res 1      ; 0 idle, 1..3 next chunk to upload
up_page:   .res 1      ; VM page being uploaded
shown_pt:  .res 1      ; pattern table on screen (0/1)
flip_pend: .res 1
pal_pend:  .res 1      ; new NES colours wait for the flip
pal_dirty: .res 1      ; NMI writes the palette
joy:       .res 1
; VM
ip:        .res 2      ; bytecode pointer in $8000-$BFFF
code_base: .res 1      ; first ROM bank of this part's bytecode
code_cur:  .res 1      ; bank mapped at $8000
cin_base:  .res 1
vid2_base: .res 1
cur_part:  .res 1
req_part:  .res 1      ; $FF none
thread:    .res 1
csp:       .res 1      ; call stack depth
opcode:    .res 1
work_page: .res 1      ; page drawn into (0-3)
front:     .res 1      ; page on screen
back:      .res 1
pal_req:   .res 1      ; $FF none
pal_bank:  .res 1      ; ROM bank of this part's palette/colour-plan block
pal_lo:    .res 1      ; palette block address in pal_bank
pal_hi:    .res 1
; drawing
color:     .res 1
zoom:      .res 2
ptx:       .res 2
pty:       .res 2
pp:        .res 2      ; polygon data pointer in $A000-$BFFF
pbank:     .res 1      ; ROM bank mapped at $A000 for polygon data
pseg:      .res 1      ; first bank of the polygon segment in use
bbw:       .res 2
bbh:       .res 2
px1:       .res 2
py1:       .res 2
nv:        .res 1
; rasteriser
qi:        .res 1
qj:        .res 1
yrow:      .res 2
hh:        .res 2
rcnt:      .res 1      ; rows left to draw in this slice
cp_key:    .res 1      ; colour color_planes last worked out ($FF none)
xl:        .res 3      ; 16.8 fixed point, fraction byte first
xr:        .res 3
sl:        .res 3
sr:        .res 3
sx1:       .res 1
sx2:       .res 1
spy:       .res 1
c0:        .res 1
c1:        .res 1
mode:      .res 1      ; 0 solid, 1 blend, 2 copy from page 0
p0:        .res 2
p1:        .res 2
s0:        .res 2
s1:        .res 2
lmask:     .res 1
rmask:     .res 1
tx1:       .res 1
tx2:       .res 1
; maths
m1:        .res 2
m2:        .res 2
prod:      .res 4
sign:      .res 1
vecjmp:    .res 2
frames:    .res 2      ; display updates since boot (for tests)
vmframes:  .res 2      ; VM frames since boot (for tests)
; page bookkeeping
dmin:      .res 1      ; lowest line drawn since the last mark_dirty ($FF none)
dmax:      .res 1      ; highest line drawn
cjmp:      .res 2      ; copy_rows' jump vector
up_next:   .res 1
snd_ptr:   .res 2      ; music: next row in the bank at $A000
snd_tp:    .res 2      ; music: scratch pointer
snd_fl:    .res 1
; sprite subtitles: per page, the short text shown as sprites over it
psub_lo:   .res 4      ; string id ($FF in psub_hi: none)
psub_hi:   .res 4
psub_x:    .res 4      ; column (4 NES pixels)
psub_y:    .res 4      ; VM line
psub_c:    .res 4      ; VM colour
cur_sub:   .res 5      ; the subtitle in OAM now (id lo, id hi, x, y, colour)
sub_pend:  .res 1      ; the upload's last IRQ writes the subtitle tiles
spr_next:  .res 1      ; sprites on after the flip
spr_on:    .res 1
oam_next:  .res 1      ; OAM page after the flip ($70/$71 in page 0's bank)
oam_cur:   .res 1
sub_col:   .res 1      ; NES colour of the subtitle text
snd_y:     .res 1      ; first tile row the upload IRQ looks at
ex_pend:   .res 1      ; NMI: rewrite ExRAM for the flip just made
cjmp_irq:  .res 2      ; the upload IRQ's
; deferred drawing and pacing
mat_p:     .res 1      ; page being materialised
mat_off:   .res 2      ; next record in it
mat_end:   .res 2
deadline:  .res 1      ; nmi_count when the next VM tick is due
dfrac:     .res 1      ; quarter frames carried over
drops:     .res 1      ; frames dropped in a row
co0:       .res 1      ; plane bytes for odd lines (even lines: c0/c1 as set
co1:       .res 1      ; by color_planes, kept in ce0/ce1)
ce0:       .res 1
cpa:       .res 1      ; color_planes scratch
cpb:       .res 1
ce1:       .res 1
cpal:      .res 1      ; tile palette of the colour being drawn (palette << 6)
tpp:       .res 2      ; tile palette map row pointer
cnx:       .res 4      ; colour being drawn: new palette (<< 6) for a tile in palette 0-3
cnx_same:  .res 1      ; non-zero: the same palette whatever the tile had
tps:       .res 2      ; and the same row in page 0 (copy-from-page-0)
rq_any:    .res 1      ; a thread asked to start, stop, pause or resume threads
; hold Start to skip (counted in the NMI, acted on in vm_frame)
skip_t:    .res 1      ; frames Start has been held in a skippable part
skip_go:   .res 1      ; non-zero: held long enough, vm_frame switches part
skip_vis:  .res 1      ; non-zero: the countdown shows (its OAM page, $0000 sprites)
sfx_seq_ptr: .res 2    ; scripted SFX command stream pointer in DIR_BANK
sfx_n_dur: .res 1      ; noise SFX ($400C-$400F) frames left (0 idle)
sfx_n_v:   .res 1      ; 4.4 fixed-point volume
sfx_n_step:.res 1      ; signed 4.4 volume delta per frame
sfx_n_per: .res 1      ; 4.4 fixed-point noise period index (0..15)
sfx_n_psw: .res 1      ; signed 4.4 noise period delta per frame
sfx_n_mode:.res 1      ; $00 long LFSR hiss, $80 short metallic buzz
sfx_n_ch:  .res 1      ; VM channel 0-3 that started this noise
sfx_seq_dur:.res 1     ; scripted SFX frames until next step (0 idle)
sfx_seq_freq:.res 1    ; VM freq (0-39) for active script
sfx_seq_vol:.res 1     ; perceptual loudness (1-15) for active script
sfx_seq_ch:.res 1      ; VM channel 0-3 for active script
sfx_tmp:   .res 1      ; NMI-safe SFX scratch
sfx_tmp2:  .res 1      ; NMI-safe SFX scratch
sfx_oneshot:.res 1     ; non-zero while running one-shot layered SFX
; --- DPCM SFX ---
joy_tmp:    .res 1     ; NMI scratch for DMC-safe joypad double-read
joy_prev:   .res 1     ; previous joypad sample for mismatch retry
; --- Fast Rasteriser & Dirty Chunks ---
c_fast:    .res 1      ; 0..3 solid non-dithered colour index, $80 general/dithered
rchunk:    .res 12     ; per-row 4-bit dirty chunk mask (current draw_at/text; copy_page scratch)
hchg:      .res 12     ; 2 pattern-table halves x 6 packed bytes (2 rows/byte, 4 bits/row)
up_chunks: .res 6      ; packed chunks still to send for this frame (IRQ)
irq_nib:   .res 1      ; IRQ-only: active row's remaining 4-bit chunk mask
irq_ch:    .res 1      ; IRQ-only: active chunk index (0..3)
pscroll:   .res 4      ; deferred vertical scroll (signed NES lines) per page (0 = none)

; ---------------------------------------------------------------- RAM
pwait:     .res 1
sh_stale:  .res 12     ; per half, packed chunks whose PRG-RAM shadow is out of date
; baked shapes (ext.s) share bytes only the polygon decoder uses
bk_x       = bbw           ; left edge of the shape, signed NES pixels
bk_y       = bbh           ; top line, signed
bk_len     = px1           ; bytes to the next segment
bk_dy      = px1+1         ; data offset of the next line
bk_flag    = py1
bk_clip    = py1+1         ; bit 7 clip x, bit 6 clip lines
bk_col     = nv
bk_vl      = qi            ; line loop (qi, qj)
bk_vr      = yrow          ; rectangle loop
bk_cc      = hh            ; dirty chunks of this tile row so far
bk_keep    = hh+1          ; ... that the next row starts with (rectangles)
bk_pm      = xl            ; 0 solid, 1 blend, $80 copy
bk_t       = xl+1
bk_mid     = xl+2          ; whole bytes between a span's edges
.segment "BSS"
var_lo:    .res 256    ; $0200
var_hi:    .res 256    ; $0300
th_pc_lo:  .res 64     ; $0400
th_pc_hi:  .res 64
th_rq_lo:  .res 64
th_rq_hi:  .res 64
th_st:     .res 64
th_rst:    .res 64
cs_lo:     .res 64
cs_hi:     .res 64
vx_lo:     .res 64     ; $0600 polygon vertices in screen space
vx_hi:     .res 64
vy_lo:     .res 64
vy_hi:     .res 64
pkind:     .res 4      ; deferred base of each page: 0 none, 1 fill, 2 copy
pfa:       .res 4      ; fill: VM colour / copy: source page
pend_lo:   .res 4      ; bytes of deferred draw records at $7000 in the page
pend_hi:   .res 4
stage:     .res 10     ; draw record being made
xrec:      .res 10     ; draw record being drawn
max_drops: .res 1      ; frames dropped in a row before one is shown anyway, 0: show every frame
snd_on:    .res 1      ; music playing
snd_bank:  .res 1
snd_ord:   .res 1      ; order being played
snd_page:  .res 1      ; the high byte of the module's address there
snd_rows:  .res 1      ; rows left in the pattern
snd_acc:   .res 2      ; frames x 256 since the last row
snd_step:  .res 2      ; frames x 256 per row
snd_vol:   .res 4      ; channel volumes (0-63)
hsrc:      .res 2      ; page last sent to each pattern table half ($FF none)
pdsrc:     .res 4      ; page this page was last copied from, $FF if changed since
; --- Fast Rasteriser & Dirty Chunks ---
pdirty:    .res 24     ; 4 pages x 6 packed bytes (2 rows/byte, 4 bits/row = 5-tile chunks)
lut:       .res 16     ; $0700 VM colour -> palette << 6 | index (per colour plan)
lut2:      .res 16     ; second index: checkerboard with the first (dither)
lnext:     .res 64     ; colour x 4 + tile palette -> the tile's new palette << 6
cur_plan:  .res 1      ; colour plan of the palette asked for last
lut_plan:  .res 1      ; colour plan in lut/lut2/lnext ($FF none)
pal_idx:   .res 1      ; VM palette shown (or about to be, at the flip)
pal_cur:   .res 16     ; NES colours on screen ($3F00-$3F0F)
pal_next:  .res 16     ; NES colours for the next flip
bm_list:   .res 2
txt_x:     .res 2
txt_y:     .res 2
txt_x0:    .res 2
txt_any:   .res 1      ; text: every glyph line claims its tiles' palette
sfx_lock:  .res 1      ; non-zero while main thread updates SFX (NMI skips)
sfx_p_dur: .res 1      ; pulse SFX ($4000-$4003) frames left (0 idle)
sfx_p_v:   .res 1      ; 4.4 fixed-point volume
sfx_p_step:.res 1      ; 4.4 volume decay per frame
sfx_p_duty:.res 1      ; duty | $30 ($30/$70/$B0)
sfx_p_tlo: .res 1      ; 11-bit timer lo
sfx_p_thi: .res 1      ; 11-bit timer hi (0..7)
sfx_p_sw:  .res 1      ; signed timer delta per frame
sfx_p_ch:  .res 1      ; VM channel 0-3 that started this sound
sfx_t_dur: .res 1      ; triangle SFX ($4008-$400B) frames left (0 idle)
sfx_t_v:   .res 1      ; effective loudness (priority check)
sfx_t_tlo: .res 1      ; 11-bit timer lo
sfx_t_thi: .res 1      ; 11-bit timer hi (0..7)
sfx_t_sw:  .res 1      ; signed timer delta per frame
sfx_t_ch:  .res 1      ; VM channel 0-3 that started this sound
snd_m2_lo: .res 1      ; music ch 2 ($4000) timer shadow for restore after SFX
snd_m2_hi: .res 1
skip_map:  .res 16     ; per-part hold-Start skip target ($FF = not skippable)
; --- DPCM SFX ---
dpcm_active:.res 1     ; non-zero while a 2A03 DPCM hero SFX is playing
dpcm_ch:    .res 1     ; VM channel 0-3 that triggered the active DPCM SFX
ext_bad:    .res 1     ; bit per page: page 0 was drawn on since, its row extents don't count
; Tile columns drawn on per tile row since the page was last copied onto, in
; the page's own bank past its draw records (pages 1-3)
ROW_MIN    = $7F10     ; 12 bytes, $FF none
ROW_MAX    = $7F1C     ; 12 bytes, 0 none
; the draw at hand: its first and last tile column (xrec is free once read)
draw_tl    = xrec+1
draw_tr    = xrec+2
UP_NOCMP   = 0         ; so few chunks to send are not worth comparing (0: always compare)
CULL_W = 0   ; perf experiment: drop polygons with bbw+bbh <= N (320x200 units); 0 = off
PACE_WAIT   = 1        ; NMIs to wait for an in-flight upload before dropping
