; awnes runtime, extension bank (EXT_BANK, runs at $8000): draws shapes the
; converter baked into scanline segments, so nothing is decoded, zoomed,
; divided or stepped here. Original code; ships with no game data.
;
; While this runs: page being drawn at $6000, this bank at $8000, baked data
; at $A000 (its bank in pbank). FIXED reaches it through a 4-byte link the
; converter leaves in the polygon data: $01 (or $03, see bk_draw),
; bank | $80, address lo, hi.
;
; Baked shape:  +0/+1 left edge (signed, NES pixels from ptx >> 1)
;               +2 top line (signed, from scale_y(pty)), +3 width-1, +4 lines-1
;   segments:   colour | $80 if every line is the same, first line, lines,
;               then xl, xr (once, or once per line)
;   $FF ends the shape.
.segment "EXTCODE"

; X = the link's first byte: 1 always drawn baked, 3 only at zoom 1 (else the
; polygons, whose offset follows the address), anything else draws nothing.
bk_draw:
    dex
    beq @baked
    dex
    dex
    beq @zoom
    dex
    dex
    bne @none
    jmp bk_overlay
@zoom:
    lda zoom+1
    bne @poly
    lda zoom
    cmp #64
    beq @baked
@poly:
    ldy #3
    lda (pp),y
    sta tmp0
    iny
    lda (pp),y
    sta tmp1
    jsr seek_poly
    jmp draw_shape
@none:
    rts
@baked:
    jsr bk_follow
    ; origin: bk_x = (ptx >> 1) + left, bk_y = scale_y(pty) + top
    lda ptx+1
    cmp #$80
    ror a
    sta tmp1
    lda ptx
    ror a
    clc
    ldy #0
    adc (pp),y
    sta bk_x
    iny
    lda tmp1
    adc (pp),y
    sta bk_x+1
    lda pty
    sta tmp0
    lda pty+1
    sta tmp1
    jsr scale_y
    ldy #2
    lda (pp),y
    bpl @tp
    dec tmp1
@tp:
    clc
    adc tmp0
    sta bk_y
    lda tmp1
    adc #0
    sta bk_y+1
    ; wholly on screen, partly, or not at all?
    lda #0
    sta bk_clip
    iny                     ; 3: width - 1
    lda bk_x+1
    beq @xpos
    cmp #$FF
    bne @out
    lda bk_x
    clc
    adc (pp),y
    bcc @out                ; right edge still left of the screen
    bcs @xclip
@xpos:
    lda bk_x
    cmp #SCR_W
    bcs @out
    adc (pp),y
    bcs @xclip
    cmp #SCR_W
    bcc @xok
@xclip:
    lda #$80
    sta bk_clip
@xok:
    iny                     ; 4: lines - 1
    lda bk_y+1
    beq @ypos
    cmp #$FF
    bne @out
    lda bk_y
    clc
    adc (pp),y
    bcc @out
    tax                     ; last line
    lda #0
    beq @ytop
@out:
    rts
@ypos:
    lda bk_y
    cmp #SCR_H
    bcs @out
    pha
    adc (pp),y
    tax
    pla
    bcs @ybot
    cpx #SCR_H
    bcc @yok
@ybot:
    pha
    lda bk_clip
    ora #$40
    sta bk_clip
    pla
    ldx #SCR_H-1
    bne @yok
@ytop:
    pha
    lda bk_clip
    ora #$40
    sta bk_clip
    pla
    cpx #SCR_H
    bcc @yok
    ldx #SCR_H-1
@yok:                       ; A = first line, X = last: the page's dirty range
    cmp dmin
    bcs @d1
    sta dmin
@d1:
    cpx dmax
    bcc @d2
    stx dmax
@d2:
    ; tile columns it can touch, for copy_page
    ldx bk_x
    lda bk_x+1
    beq @tl
    ldx #0
@tl:
    lda x_tile,x
    sta draw_tl
    lda bk_x
    clc
    ldy #3
    adc (pp),y
    tax
    lda bk_x+1
    adc #0
    bne @tr                 ; past the right edge: the last column stands
    cpx #SCR_W
    bcs @tr
    lda x_tile,x
    sta draw_tr
@tr:
    lda #$FF
    sta bk_col
    lda #5
    sta bk_len
    jmp bk_next

; ---------------------------------------------------------------- overlays
bk_follow:
    ldy #2
    lda (pp),y              ; the link: pp is just past its first byte
    pha
    dey
    lda (pp),y
    pha
    dey
    lda (pp),y
    sta pbank
    sta shA
    sta MMC5_BANKA
    pla
    sta pp
    pla
    sta pp+1
    rts

; A fixed foreground the backdrop (page 3) holds as well: on a page that is a
; copy of it, draw it only in the cells drawn on since. Its data: 48 offsets,
; 4 a tile row, 0 for nothing there, to segments in screen coordinates.
ov_base = m1
ov_row  = m2
ov_i    = m2+1
ov_bits = prod
ov_mask = xrec+3            ; 6 bytes: two rows each, as pdirty
bk_overlay:
    jsr bk_follow
    sta ov_base+1
    lda pp
    sta ov_base
    ldx sh6
    lda pdsrc,x
    cmp #3
    bne @all
    ldy page_off6,x
    ldx #0
@cp:
    lda pdirty,y
    sta ov_mask,x
    iny
    inx
    cpx #6
    bne @cp
    beq @go
@all:
    lda #$FF
    ldx #5
@fa:
    sta ov_mask,x
    dex
    bpl @fa
@go:
    lda #0
    sta bk_x
    sta bk_x+1
    sta bk_y
    sta bk_y+1
    sta bk_clip
    sta ov_row
    sta ov_i
    sta draw_tl
    lda #TILES_W-1
    sta draw_tr
    lda #$FF
    sta bk_col
@row:
    lda ov_row
    lsr a
    tax
    lda ov_mask,x
    bcs @odd
    and #$0F
    bcc @bits
@odd:
    lsr a
    lsr a
    lsr a
    lsr a
@bits:
    sta ov_bits
    beq @skip
    lda ov_row              ; the page's dirty range
    asl a
    asl a
    asl a
    cmp dmin
    bcs @d1
    sta dmin
@d1:
    ora #7
    cmp dmax
    bcc @cell
    sta dmax
@cell:
    lsr ov_bits
    bcc @next
    ldy ov_i
    iny
    lda (ov_base),y
    beq @low                ; under 256, or nothing
    clc
    adc ov_base+1
    sta pp+1
    dey
    lda (ov_base),y
@at:
    clc
    adc ov_base
    sta pp
    bcc @draw
    inc pp+1
@draw:
    lda #0
    sta bk_len
    jsr bk_next
@next:
    inc ov_i
    inc ov_i
    lda ov_bits
    bne @cell
@skip:
    inc ov_row
    lda ov_row
    cmp #12
    beq @r
    asl a
    asl a
    asl a
    sta ov_i
    bne @row
@low:
    lda ov_base+1
    sta pp+1
    dey
    lda (ov_base),y
    beq @next
    bne @at
@r:
    rts

; ---------------------------------------------------------------- segments
bk_next:
    lda pp
    clc
    adc bk_len
    sta pp
    bcc @h
    inc pp+1
@h:
    ldy #0
    lda (pp),y
    cmp #$FF
    bne @seg
    rts
@seg:
    sta bk_flag             ; bit 7: rectangle
    and #$1F
    cmp bk_col
    beq @same
    jsr bk_colour
@same:
    ldy #2
    lda (pp),y
    sta rcnt
    asl a
    adc #3                  ; carry clear: at most 96 lines
    bit bk_flag
    bpl @ln
    lda #5
@ln:
    sta bk_len
    lda #3
    sta bk_dy
    dey
    lda (pp),y
    clc
    adc bk_y
    sta spy
    bit bk_clip
    bvc @vis
    jsr bk_clipy
    bcc bk_next
@vis:
    ldx spy
    lda x_rlo,x
    sta p0
    lda x_rhi,x
    sta p0+1
    lda #0
    sta bk_cc
    sta bk_keep
    bit bk_flag
    bmi @rect
    jmp (bk_vl)
@rect:
    jsr bk_fetch
    bcc bk_next
    lda bk_cc
    sta bk_keep
    jmp (bk_vr)

bk_segend:                  ; the last row's dirty chunks
    ldx spy
    lda x_row,x
    tax
    lda bk_cc
    ora rchunk,x
    sta rchunk,x
bk_nextj:
    jmp bk_next

; clip a segment to lines 0..SCR_H-1: spy (from the 8-bit sum), rcnt, bk_dy
bk_clipy:
    ldy #1
    lda bk_y
    clc
    adc (pp),y
    lda bk_y+1
    adc #0
    beq @below
    ; starts above the screen: skip -spy lines
    lda #0
    sec
    sbc spy
    sta tmp0                ; lines to skip
    lda rcnt
    sec
    sbc tmp0
    bcc @none
    beq @none
    sta rcnt
    lda #0
    sta spy
    bit bk_flag
    bmi @below
    lda tmp0
    asl a
    adc #3
    sta bk_dy
@below:
    lda #SCR_H
    sec
    sbc spy
    bcc @none
    beq @none
    cmp rcnt
    bcs @ok
    sta rcnt
@ok:
    sec
    rts
@none:
    clc
    rts

; next line's xl/xr -> sx1/sx2 (also X/Y), tx1, chunk bits; C = 0: off screen
bk_fetch:
    ldy bk_dy
    bit bk_clip
    bmi @clip
    lda (pp),y
    clc
    adc bk_x
    tax
    iny
    lda (pp),y
    adc bk_x                ; carry clear: the sum above stays on screen
    iny
    sty bk_dy
    tay
@got:
    stx sx1
    sty sx2
    lda x_clo,x
    and x_chi,y
    ora bk_cc
    sta bk_cc
    lda x_tile,x
    sta tx1
    sec
    rts
@clip:
    lda (pp),y
    clc
    adc bk_x
    tax
    lda bk_x+1
    adc #0
    beq @lpos
    bmi @lneg
@skip:
    iny
    iny
    sty bk_dy
    clc
    rts
@lneg:
    ldx #0
    beq @right
@lpos:
    cpx #SCR_W
    bcs @skip
@right:
    iny
    lda (pp),y
    iny
    sty bk_dy
    clc
    adc bk_x
    tay
    lda bk_x+1
    adc #0
    bmi @no
    bne @rmax
    cpy #SCR_W
    bcc @got
@rmax:
    ldy #SCR_W-1
    bne @got
@no:
    clc
    rts

; ---------------------------------------------------------------- lines
; A = x_ev flags of line spy: bit 7 tile palettes (lines 2, 6), bit 6 the
; tile row ends (its dirty chunks). bk_ev2: the line drew nothing.
bk_ev2:
    and #$40
bk_ev:
    sta bk_t
    asl a
    bcc @flush
    ldx spy
    lda x_r20,x
    sta tpp
    lda #>TILEPAL
    sta tpp+1
    ldy sx2
    lda x_tile,y
    sta tx2
    lda bk_pm
    beq @solid
    bmi @copy
    bpl @flush              ; blend leaves the tile palettes alone
@solid:
    jsr bk_tpal
@flush:
    bit bk_t
    bvc @r
    ldx spy
    lda x_row,x
    tax
    lda bk_cc
    ora rchunk,x
    sta rchunk,x
    lda bk_keep
    sta bk_cc
@r:
    rts
@copy:                      ; copy-from-page-0: that page's tile palettes too
    lda tpp
    sta tps
    lda #>(TILEPAL+$4000)
    sta tps+1
    jsr bk_map0
    ldy tx1
@pc:
    lda (tps),y
    sta (tpp),y
    cpy tx2
    iny
    bcc @pc
    jsr bk_mapd
    jmp @flush

bk_map0:                    ; page 0 at $A000
    lda #0
    sta shA
    sta MMC5_BANKA
    rts
bk_mapd:                    ; baked data at $A000
    lda pbank
    sta shA
    sta MMC5_BANKA
    rts

; as util_span_tpal (no text here)
bk_tpal:
    ldy tx1
    cpy tx2
    bne @wide
    lda sx2
    sec
    sbc sx1
    cmp #3
    bcc @none
    sty tmp0
    bcs @go
@wide:
    lda sx1
    and #7
    cmp #5
    bcc @l
    iny
@l:
    ldx tx2
    lda sx2
    and #7
    cmp #3
    bcs @r
    dex
@r:
    stx tmp0
    cpy tmp0
    beq @go
    bcs @none
@go:
    lda cnx_same
    beq @each
    lda cnx
@ps:
    sta (tpp),y
    cpy tmp0
    iny
    bcc @ps
@none:
    rts
@each:
    lda (tpp),y
    asl a
    rol a
    rol a
    and #3
    tax
    lda cnx,x
    sta (tpp),y
    cpy tmp0
    iny
    bcc @each
    rts

; What a plane's bytes get: P1 set, P0 cleared, PN left alone, PG the colour
; byte in c0/c1 (dither), PC page 0's bytes (s0).
P0 = 0
P1 = 1
PN = 2
PG = 3
PC = 4

.macro EDGE pm, mask, nmask, cb   ; byte (p0),y under a mask
  .if pm = P1
    lda mask
    ora (p0),y
    sta (p0),y
  .elseif pm = P0
    lda nmask
    and (p0),y
    sta (p0),y
  .elseif pm = PG
    lda (p0),y
    eor cb
    and mask
    eor (p0),y
    sta (p0),y
  .elseif pm = PC
    lda (p0),y
    eor (s0),y
    and mask
    eor (p0),y
    sta (p0),y
  .endif
.endmacro

.macro PLANE pm, cb               ; bytes tx1..tx2 of one plane, Y at the first
  .local m, r
  .if pm <> PN
    EDGE pm, lmask, s1, cb
    iny
    ldx bk_mid
    beq r
   .if pm = P1
    lda #$FF
   .elseif pm = P0
    lda #0
   .elseif pm = PG
    lda cb
   .endif
m:
   .if pm = PC
    lda (s0),y
   .endif
    sta (p0),y
    iny
    dex
    bne m
r:
    EDGE pm, rmask, s1+1, cb
  .endif
.endmacro

.macro MASK1                      ; one tile: lmask, ~lmask in s1
    lda x_lm,x
    and x_rm,y
    sta lmask
    eor #$FF
    sta s1
.endmacro

.macro MASK2                      ; several: both edges, bytes between
    lda x_lm,x
    sta lmask
    eor #$FF
    sta s1
    lda x_rm,y
    sta rmask
    eor #$FF
    sta s1+1
    clc
    lda x_tile,y
    sbc tx1                 ; tx2 - tx1 - 1
    sta bk_mid
.endmacro

.macro PREP pm                    ; per line: dither parity, page 0 pointer
  .local odd, ok
  .if pm = PG
    lda spy
    lsr a
    bcs odd
    lda ce0
    sta c0
    lda ce1
    jmp ok
odd:
    lda co0
    sta c0
    lda co1
ok:
    sta c1
  .elseif pm = PC
    lda p0
    sta s0
    lda p0+1
    eor #$C0                ; $6xxx -> $Axxx
    sta s0+1
    jsr bk_map0
  .endif
.endmacro

.macro ADVANCE pm, loop           ; one line down, or the segment's end
  .local n, go, noc
  .if pm = PC
    jsr bk_mapd
  .endif
    ldx spy
    lda x_ev,x
    beq n
    jsr bk_ev
n:
    dec rcnt
    bne go
    jmp bk_segend
go:
    inc spy
    lda p0
    clc
    adc #TILES_W*2
    sta p0
    bcc noc
    inc p0+1
noc:
    jmp loop
.endmacro

.macro ONE pa, pb                 ; tile tx1 only
    ldy tx1
    EDGE pa, lmask, s1, c0
  .if pb <> PN
    ldx sx1
    ldy x_tile20,x
    EDGE pb, lmask, s1, c1
  .endif
.endmacro

.macro MANY pa, pb
  .if pa <> PN
    ldy tx1
    PLANE pa, c0
  .endif
    ldx sx1
    ldy x_tile20,x
    PLANE pb, c1
.endmacro

.macro DRAWER lines, rect, pa, pb
  .local r1, rn, ron, noc, go, n, fclip, got, gotj, wide, rj
fclip:
    jsr bk_fetch
    lda tx1
    bcs gotj
    ldx spy                 ; nothing of this line on screen
    lda x_ev,x
    beq n
    jsr bk_ev2
n:
    dec rcnt
    bne go
    jmp bk_segend
go:
    inc spy
    lda p0
    clc
    adc #TILES_W*2
    sta p0
    bcc noc
    inc p0+1
noc:
    jmp lines
gotj:
    jmp got
lines:
    ldy bk_dy
    bit bk_clip
    bmi fclip
    lda (pp),y              ; bk_fetch in line: the commonest path
    clc
    adc bk_x
    tax
    stx sx1
    iny
    lda (pp),y
    adc bk_x
    iny
    sty bk_dy
    tay
    sty sx2
    lda x_clo,x
    and x_chi,y
    ora bk_cc
    sta bk_cc
    lda x_tile,x
    sta tx1
got:
    cmp x_tile,y
    bne wide
    MASK1
    PREP pb
    ONE pa, pb
    ADVANCE pb, lines
wide:
    MASK2
    PREP pb
    MANY pa, pb
    ADVANCE pb, lines
rect:
    lda tx1
    cmp x_tile,y
    beq rj
    jmp rn
rj:
    MASK1
r1:
    PREP pb
    ONE pa, pb
    ADVANCE pb, r1
rn:
    MASK2
ron:
    PREP pb
    MANY pa, pb
    ADVANCE pb, ron
.endmacro

    DRAWER bk_l0, bk_r0, P0, P0
    DRAWER bk_l1, bk_r1, P1, P0
    DRAWER bk_l2, bk_r2, P0, P1
    DRAWER bk_l3, bk_r3, P1, P1
    DRAWER bk_lb, bk_rb, PN, P1     ; blend
    DRAWER bk_lg, bk_rg, PG, PG     ; dither
    DRAWER bk_lc, bk_rc, PC, PC     ; copy from page 0

bk_vtab:
    .word bk_l0, bk_r0, bk_l1, bk_r1, bk_l2, bk_r2, bk_l3, bk_r3
    .word bk_lb, bk_rb, bk_lg, bk_rg, bk_lc, bk_rc, bk_nextj, bk_nextj

; A = the segment's colour: loop vectors, plane bytes, tile palettes
bk_colour:
    sta bk_col
    cmp #$10
    beq @blend
    cmp #$11
    beq @copy
    and #$0F
    cmp cp_key
    beq @have
    jsr bk_planes
@have:
    lda #0
    sta bk_pm
    lda c_fast
    bpl @set
    lda #5                  ; dithered
    bne @set
@blend:
    lda #1
    sta bk_pm
    lda #4
    bne @set
@copy:
    lda #$80
    sta bk_pm
    lda sh6                 ; page 0 onto itself: nothing to do
    beq @self
    lda #6
    bne @set
@self:
    lda #7
@set:
    asl a
    asl a
    tax
    lda bk_vtab,x
    sta bk_vl
    lda bk_vtab+1,x
    sta bk_vl+1
    lda bk_vtab+2,x
    sta bk_vr
    lda bk_vtab+3,x
    sta bk_vr+1
    rts

; as util_color_planes, by table
bk_planes:
    sta cp_key
    tax
    lda lut,x
    and #$C0
    sta cpal
    lda lut2,x
    sta cpb
    lda lut,x
    and #3
    sta cpa
    asl a
    asl a
    ora cpb
    tay
    lda x_e0,y
    sta ce0
    sta c0
    lda x_e1,y
    sta ce1
    sta c1
    lda x_o0,y
    sta co0
    lda x_o1,y
    sta co1
    lda cpa
    cmp cpb
    beq @cf
    lda #$80
@cf:
    sta c_fast
    txa
    asl a
    asl a
    tax
    lda lnext,x
    sta cnx
    lda lnext+1,x
    sta cnx+1
    lda lnext+2,x
    sta cnx+2
    lda lnext+3,x
    sta cnx+3
    ldx #0
    lda cnx
    cmp cnx+1
    bne @diff
    cmp cnx+2
    bne @diff
    cmp cnx+3
    bne @diff
    inx
@diff:
    stx cnx_same
    rts

; ---------------------------------------------------------------- pages
; ---------------------------------------------------------------- fill
util_fill_fast:
    .include "gen/fillfast.inc"

; the front page's tile palette map gets the 4 KB CHR bank the upload writes
; to (the hidden pattern table), so chunk 4 can copy it to ExRAM as it is

.include "gen/xtables.inc"
