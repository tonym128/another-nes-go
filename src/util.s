; awnes runtime, util bank (runs at $8000 while the VM's bytecode isn't mapped):
; start-up, part loading, bitmaps and text.

.segment "UTILCODE"

util_init:
    lda #$FF
    sta cp_key              ; no colour worked out yet
    ; CHR-RAM: clear both pattern tables, then the border tile
    bit PPUSTATUS
    lda #$00
    sta PPUADDR
    sta PPUADDR
    ldy #$20
    ldx #0
@clr:
    sta PPUDATA
    inx
    bne @clr
    dey
    bne @clr
    ; (the border tile stays blank: colour 0 is the black backdrop)
    ; hold-Start-to-skip countdown tiles: 240 on in the $0000 pattern table
    lda #>(SKIP_TILE*16)
    sta PPUADDR
    lda #<(SKIP_TILE*16)
    sta PPUADDR
    ldx #0
@sk:
    lda skip_chr,x
    sta PPUDATA
    inx
    cpx #SKIP_TILES*16
    bne @sk
    ; nametable: border tiles, the 20x12 window numbered 0-239
    lda #$20
    sta PPUADDR
    lda #$00
    sta PPUADDR
    lda #0
    sta tmp0                ; row
@nrow:
    lda #0
    sta tmp1                ; column
@ncol:
    lda #BORDER_TILE
    ldx tmp0
    cpx #WIN_ROW
    bcc @put
    cpx #WIN_ROW+12
    bcs @put
    ldx tmp1
    cpx #WIN_COL
    bcc @put
    cpx #WIN_COL+TILES_W
    bcs @put
    ; (row - WIN_ROW) * 20 + col - WIN_COL
    lda tmp0
    sec
    sbc #WIN_ROW
    asl a
    asl a
    sta tmp2
    asl a
    asl a
    clc
    adc tmp2
    clc
    adc tmp1
    sec
    sbc #WIN_COL
@put:
    sta PPUDATA
    inc tmp1
    lda tmp1
    cmp #32
    bne @ncol
    inc tmp0
    lda tmp0
    cmp #30
    bne @nrow
    ; attributes: palette 1 (window) inside, palette 0 (black border) outside
    ldx #0
@attr:
    lda attr_tab,x
    sta PPUDATA
    inx
    cpx #64
    bne @attr
    ; palette 0: backdrop + border colour 3, black for the whole frame.
    ; Written once here — rendering is off, so v is stable and the write
    ; cannot race the fetcher. Nothing ever writes palette 0 again.
    bit PPUSTATUS
    lda #$3F
    sta PPUADDR
    lda #$00
    sta PPUADDR
    lda #$0F
    sta PPUDATA
    sta PPUDATA
    sta PPUDATA
    sta PPUDATA
    ; sprite palettes 1 and 2: the countdown (white text, yellow digit, black
    ; shadow); the NMI only rewrites $3F00-$3F12, so these stay
    lda #$3F
    sta PPUADDR
    lda #$15
    sta PPUADDR
    lda #$30
    sta PPUDATA
    lda #$0F
    sta PPUDATA
    sta PPUDATA
    lda #$3F
    sta PPUADDR
    lda #$19
    sta PPUADDR
    lda #$28
    sta PPUDATA
    lda #$0F
    sta PPUDATA
    sta PPUDATA
    ; black until the first palette
    ldx #15
    lda #$0F
@pc:
    sta pal_cur,x
    dex
    bpl @pc
    lda #1
    sta pal_dirty
    ; ExRAM: clear it as plain RAM (mode 2), then extended attributes (mode 1):
    ; every tile picks its palette and 4 KB CHR bank from its ExRAM byte
    lda #2
    sta MMC5_EXMODE
    lda #0
    tax
@ex:
    sta EXRAM,x
    sta EXRAM+$100,x
    sta EXRAM+$200,x
    sta EXRAM+$300,x
    inx
    bne @ex
    lda #1
    sta MMC5_EXMODE
    ; clear the four pages (PRG-RAM banks 0-3)
    ldx #3
@pg:
    stx MMC5_BANK6
    lda #$60
    sta ptr0+1
    lda #0
    sta ptr0
    tay
@pgb:
    sta (ptr0),y
    iny
    bne @pgb
    inc ptr0+1
    ldy ptr0+1
    cpy #$80
    ldy #0
    bcc @pgb
    dex
    bpl @pg
    ; sound: 2A03 pulses, triangle and noise (kept silent when idle), MMC5 pulses
    lda #$0F
    sta $4015
    lda #$03
    sta $5015
    lda #$08                ; sweep units off
    sta $4001
    sta $4005
    lda #$30
    sta $400C
    jsr sfx_silence
    jsr snd_silence
    ; subtitles: none on any page; both OAM pages (in page 0's bank) hidden
    ldx #3
    lda #$FF
    sta cur_sub+1
@ps:
    sta psub_hi,x
    dex
    bpl @ps
    lda #0
    sta MMC5_BANK6
    tax
    lda #$FF
@oh:
    sta $7000,x
    sta $7100,x
    inx
    bne @oh
    lda #OAM_A
    sta oam_cur
    sta oam_next
    ; the countdown's OAM page: its sprites, the rest hidden (bank 0 still mapped)
    ldx #0
    lda #$FF
@ko:
    sta SKIP_OAM*256,x
    inx
    bne @ko
@kc:
    lda skip_oam,x
    sta SKIP_OAM*256,x
    inx
    cpx #SKIP_NSPR*4
    bne @kc
    ; page bookkeeping: no page is a copy of another yet
    ldx #3
    lda #$FF
@pd:
    sta pdsrc,x
    dex
    bpl @pd
    sta dmin
    sta hsrc                ; neither pattern table half holds a page yet
    sta hsrc+1
    ldx #11                 ; no shadow is up to date
@stale:
    sta sh_stale,x
    dex
    bpl @stale
    lda #0
    sta dmax
    ; VM state
    ldx #63
@th:
    lda #$FF
    sta th_pc_lo,x
    sta th_pc_hi,x
    sta th_rq_lo,x
    sta th_rq_hi,x
    lda #0
    sta th_st,x
    sta th_rst,x
    dex
    bpl @th
    lda #2
    sta front
    sta work_page
    lda #1
    sta back
    lda #$FF
    sta pal_req
    ; variables from the directory, then the first part
    jsr map_dir
    ldx #15                 ; hold Start to skip: per-part target table ($FF none)
@skm:
    lda DIR_SKIPTAB,x
    sta skip_map,x
    dex
    bpl @skm
    lda #$3C
    sta var_lo+VAR_RANDOM
    lda #$5A
    sta var_hi+VAR_RANDOM
    lda DIR_INIT
    sta ptr0
    lda DIR_INIT+1
    sta ptr0+1
    ldx DIR_NINIT
    beq @noinit
    ldy #0
@iv:
    lda (ptr0),y
    sta tmp0
    iny
    lda (ptr0),y
    sta tmp1
    iny
    lda (ptr0),y
    iny
    stx tmp2
    ldx tmp0
    sta var_hi,x
    lda tmp1
    sta var_lo,x
    ldx tmp2
    dex
    bne @iv
@noinit:
    lda DIR_FIRSTPART
    sta req_part
    rts
@border:
    sta PPUADDR
    lda #<(BORDER_TILE*16)
    sta PPUADDR
    ldx #16
    lda #$FF
@bt:
    sta PPUDATA
    dex
    bne @bt
    rts

; 16x15 attribute blocks of 16x16 pixels; the window covers blocks 3-12, rows 4-9
attr_tab:
    .include "gen/attr.inc"

; ---------------------------------------------------------------- parts
util_load_part:
    jsr map_dir
    lda req_part
    and #15
    asl a
    asl a
    asl a
    tax
    lda DIR_PARTS+3,x
    bne @valid
    lda #$FF                ; no such part: carry on with the current one
    sta req_part
    rts
@valid:
    sta pal_bank            ; DIR_PARTS+3 is the part's colour-block ROM bank
    jsr sfx_silence
    lda req_part
    sta cur_part
    lda #$FF
    sta req_part
    lda DIR_PARTS,x
    sta code_base
    sta code_cur
    lda DIR_PARTS+1,x
    sta cin_base
    lda DIR_PARTS+2,x
    sta vid2_base
    lda DIR_PARTS+4,x
    sta pal_lo
    sta ptr0
    lda DIR_PARTS+5,x
    sta pal_hi
    sta ptr0+1
    lda DIR_PARTS+6,x
    sta bm_list
    lda DIR_PARTS+7,x
    sta bm_list+1
    jsr map_pal
    ldy #0                  ; colour plan of palette 0 until one is asked for
    lda (ptr0),y
    sta cur_plan
    sta tmp2
    jsr util_load_plan
    ldx #63
@th:
    lda #$FF
    sta th_pc_lo,x
    sta th_pc_hi,x
    sta th_rq_lo,x
    sta th_rq_hi,x
    lda #0
    sta th_st,x
    sta th_rst,x
    dex
    bpl @th
    lda #0
    sta th_pc_lo
    sta th_pc_hi
    rts

; ---------------------------------------------------------------- music
; m1 = module resource (0: tempo change or stop), m2 = delay (0: the module's
; own), tmp4 = first order. Called through call_util from op_music.
; tmp2 = colour plan -> lut, lut2 and lnext. The part's colour block:
; +0 plan of each VM palette (32), +32 NES colours (32 x 16), +544 the
; part's 4 text colours, +548 their own NES colour per palette (32 x 4, for
; subtitles), +676 plans of 48 bytes: lut (16), lut2 (16), next palettes
; (16: 2 bits per palette a tile can have, low first), unpacked to lnext
; (64: colour x 4 + tile palette -> palette << 6)
util_load_plan:
    lda #$FF
    sta cp_key              ; new colours: color_planes works them out again
    lda tmp2
    sta lut_plan
    jsr map_pal
    lda pal_lo
    clc
    adc #<676
    sta ptr0
    lda pal_hi
    adc #>676
    sta ptr0+1
    ldx tmp2
    beq @at
@add:
    lda ptr0
    clc
    adc #48
    sta ptr0
    bcc @n
    inc ptr0+1
@n:
    dex
    bne @add
@at:
    ldy #31
@a:
    lda (ptr0),y
    sta lut,y
    dey
    bpl @a
    ldx #0                  ; next palettes: 2 bits each -> palette << 6
    ldy #32
@b:
    lda (ptr0),y
    sta tmp3
    lda #4
    sta tmp4
@k:
    lda tmp3
    ror a
    ror a
    ror a                   ; bits 1-0 -> 7-6
    and #$C0
    sta lnext,x
    lsr tmp3
    lsr tmp3
    inx
    dec tmp4
    bne @k
    iny
    cpy #48
    bne @b
    rts

; hold Start to skip: the part being left stops its sound, as the original
; engine does at every part change (vm_frame has asked for the new part)
util_skip:
    lda #0
    sta snd_on
    jsr sfx_silence
    jmp snd_silence

; Select button: open the access-code screen (part 16008) when present in the ROM
util_code_screen:
    jsr map_dir
    lda DIR_PARTS+64+3      ; part index 8 (16008): pal_bank != 0 when present
    beq @none
    lda #8
    sta req_part
    jmp util_skip
@none:
    rts

util_music:
    lda m1
    ora m1+1
    bne @start
    lda m2
    ora m2+1
    beq @stop
    jmp snd_tempo
@stop:
    lda #0
    sta snd_on
    jmp snd_silence
@start:
    jsr map_dir
    lda DIR_MUSIC
    sta ptr0
    lda DIR_MUSIC+1
    sta ptr0+1
    ldy #0
@find:
    lda (ptr0),y
    iny
    and (ptr0),y
    cmp #$FF
    beq @stop               ; not converted: stay silent
    dey
    lda (ptr0),y
    cmp m1
    bne @nx
    iny
    lda m1+1                ; (a resource's high byte is 0: the module's
    beq @got                ; page in its bank is there instead)
    dey
@nx:
    iny
    iny
    iny
    bne @find
@got:
    lda #0
    sta snd_on              ; the NMI leaves the player alone meanwhile
    lda (ptr0),y
    ora #$A0
    sta snd_page
    iny
    lda (ptr0),y
    pha
    jsr snd_silence
    pla
    ora #ROM
    sta snd_bank
    sta shA
    sta MMC5_BANKA
    jsr snd_orders
    iny
    lda (snd_ptr),y
    sta snd_step
    iny
    lda (snd_ptr),y
    sta snd_step+1
    lda m2
    ora m2+1
    beq @own
    jsr snd_tempo
@own:
    lda tmp4
    sta snd_ord
    jsr snd_orders
    cmp snd_ord
    beq @r
    bcc @r
    jsr snd_seek
    lda #0
    sta snd_acc
    sta snd_acc+1
    lda snd_step
    ora snd_step+1
    bne @go
    inc snd_step+1          ; never a zero step
@go:
    lda #1
    sta snd_on
@r:
    rts

; delay in m2 -> snd_step = delay x 60 / 7050 ms, in frames x 256 (= delay x 34 / 256)
snd_tempo:
    lda #34
    sta $5206
    lda m2
    sta $5205
    lda $5206
    sta tmp5
    lda m2+1
    sta $5205
    lda $5205
    clc
    adc tmp5
    sta snd_step
    lda $5206
    adc #0
    sta snd_step+1
    ora snd_step
    bne @r
    inc snd_step
@r:
    rts

; the module's number of orders -> A; snd_ptr at its start, Y = 0
snd_orders:
    ldy #0
    sty snd_ptr
    lda snd_page
    sta snd_ptr+1
    lda (snd_ptr),y
    rts

; snd_ord -> snd_ptr at that order's pattern, 64 rows (module bank at $A000)
snd_seek:
    jsr snd_orders
    sta snd_rows            ; (for now)
    lda #3
    sta snd_ptr
    ldy snd_ord
    lda (snd_ptr),y         ; the pattern's slot
    asl a
    clc
    adc snd_rows
    tay                     ; 2 x slot + orders (assumes fewer than 128 of each)
    lda (snd_ptr),y
    pha
    inc snd_ptr
    lda (snd_ptr),y
    sta snd_ptr+1
    pla
    sta snd_ptr
    lda #64
    sta snd_rows
    rts

snd_silence:
    lda #$30
    sta $5000
    sta $5004
    sta $4004
    ldx sfx_p_dur
    bne @keep_p
    sta $4000
@keep_p:
    ldx #3
    lda #0
@v:
    sta snd_vol,x
    dex
    bpl @v
    rts

; stop all synthesised SFX voices and DPCM cleanly (called on init, part load, skip)
sfx_silence:
    inc sfx_lock
    lda #0
    sta sfx_p_dur
    sta sfx_t_dur
    sta sfx_n_dur
    sta sfx_seq_dur
    sta dpcm_active
    sta $4008
    sta $400B
    lda #$0F
    sta $4015               ; stop any active 2A03 DMC playback
    lda #$30
    sta $4000
    sta $400C
    dec sfx_lock
    rts

; one frame (from the NMI): music rows due by now, then SFX envelope & sweep
util_snd_frame:
    lda snd_on
    beq @sfx
    lda snd_bank
    sta MMC5_BANKA
    inc snd_acc+1
@due:
    lda snd_acc
    cmp snd_step
    lda snd_acc+1
    sbc snd_step+1
    bcc @sfx
    lda snd_acc
    sec
    sbc snd_step
    sta snd_acc
    lda snd_acc+1
    sbc snd_step+1
    sta snd_acc+1
    jsr snd_row
    lda snd_on
    bne @due
@sfx:
    jmp util_sfx_frame

snd_row:
    ldy #0
    lda (snd_ptr),y
    sta snd_fl
    iny
    and #$10
    beq @nomark
    lda (snd_ptr),y         ; mark: the scripts wait on this variable
    sta var_lo+VAR_MUSICMARK
    iny
    lda (snd_ptr),y
    sta var_hi+VAR_MUSICMARK
    iny
@nomark:
    ldx #0
@ch:
    lsr snd_fl
    bcc @next
    lda (snd_ptr),y
    iny
    cmp #$40
    beq @stop
    bcs @vol
    sty snd_y
    sta snd_vol,x           ; note: volume, then the timer
    jsr snd_setvol
    lda (snd_ptr),y
    iny
    sty snd_y
    jsr snd_timer_lo
    lda (snd_ptr),y
    iny
    sty snd_y
    ora #$08                ; length counter loaded (halted): keeps sounding
    jsr snd_timer_hi
    jmp @next
@stop:
    sty snd_y
    lda #0
    sta snd_vol,x
    jsr snd_setvol
    jmp @next
@vol:
    sty snd_y
    and #$3F
    sta snd_vol,x
    jsr snd_setvol
@next:
    inx
    cpx #4
    bne @ch
    tya
    clc
    adc snd_ptr
    sta snd_ptr
    bcc @p
    inc snd_ptr+1
@p:
    dec snd_rows
    bne @r
    inc snd_ord
    jsr snd_orders
    cmp snd_ord
    beq @end
    bcs @more
@end:
    lda #0                  ; end of the module
    sta snd_on
    jmp snd_silence
@more:
    jmp snd_seek
@r:
    rts

; channel X: 0-1 the MMC5 pulses ($5000/$5004), 2-3 the 2A03 pulses ($4000/$4004)
snd_setvol:                 ; A = volume 0-63 (keeps X and Y)
    lsr a
    lsr a
    ora #$B0                ; 50% duty, constant volume, length counter halted
    ldy #0
    beq snd_write
snd_timer_lo:
    cpx #2
    bne @tl
    sta snd_m2_lo
@tl:
    ldy #2
    bne snd_write
snd_timer_hi:
    cpx #2
    bne @th
    sta snd_m2_hi
@th:
    ldy #3
snd_write:                  ; A to register Y of channel X
    sty snd_tp+1
    ldy snd_y
    sty snd_tp
    pha
    txa
    cmp #2
    and #1
    asl a
    asl a
    ora snd_tp+1
    tay
    pla
    bcs @apu
    sta $5000,y
    ldy snd_tp
    rts
@apu:
    cpx #2                  ; ch 2 ($4000-$4003) yields to Pulse SFX while active
    bne @apu_w
    pha
    lda sfx_p_dur
    ora sfx_lock
    beq @apu_ok
    pla
    ldy snd_tp
    rts
@apu_ok:
    pla
@apu_w:
    sta $4000,y
    ldy snd_tp
    rts

; ---------------------------------------------------------------- sound effects
; Synthesised pulse ($4000-$4003), triangle ($4008-$400B) and sculpted noise
; ($400C-$400F) SFX driven by DIR_SFX. Entries with dur < $80 are classic
; single-voice descriptors; entries with dur >= $80 point to multi-voice /
; multi-stage keyframe streams in DIR_BANK.
; Called via call_util from op_sound: m1=res, tmp2=freq(0-39), tmp3=vol(0-63), tmp4=ch(0-3).
util_sound:
    lda tmp3
    bne @play
    ; vol == 0: silence whichever voices/sequence were started by VM channel tmp4
    inc sfx_lock
    lda sfx_seq_dur
    beq @stop_p
    lda sfx_seq_ch
    cmp tmp4
    bne @stop_p
    lda #0
    sta sfx_seq_dur
@stop_p:
    lda sfx_p_dur
    beq @stop_t
    lda sfx_p_ch
    cmp tmp4
    bne @stop_t
    lda #0
    sta sfx_p_dur
    jsr sfx_p_release
@stop_t:
    lda sfx_t_dur
    beq @stop_n
    lda sfx_t_ch
    cmp tmp4
    bne @stop_n
    lda #0
    sta sfx_t_dur
    sta $4008
    sta $400B
@stop_n:
    lda sfx_n_dur
    beq @stop_dpcm
    lda sfx_n_ch
    cmp tmp4
    bne @stop_dpcm
    lda #0
    sta sfx_n_dur
    lda #$30
    sta $400C
@stop_dpcm:
    lda dpcm_active
    beq @stop_done
    lda dpcm_ch
    cmp tmp4
    bne @stop_done
    lda #0
    sta dpcm_active
    lda #$0F
    sta $4015
@stop_done:
    dec sfx_lock
    rts
@play:
    lda m1+1
    beq @play_ok
    rts
@play_ok:
    jsr map_dir
    ; Check optional 2A03 DPCM hero SFX table (MMC5_BANKC is exclusive to DMC).
    lda tmp3
    cmp #4
    bcs @dscan
    jmp @dpcm_done
@dscan:
    lda DIR_DPCM
    sta ptr0
    lda DIR_DPCM+1
    sta ptr0+1
@dfind:
    ldy #0
    lda (ptr0),y
    cmp #$FF
    bne @dfind_chk
    jmp @dpcm_done
@dfind_chk:
    cmp m1
    beq @dfound
    lda ptr0
    clc
    adc #5
    sta ptr0
    bcc @dfind
    inc ptr0+1
    bne @dfind
@dfound:
    iny
    lda (ptr0),y
    sta tmp5                ; ROM bank (0..127)
    iny
    lda (ptr0),y
    sta tmp6                ; addr64 ($C000 + addr64*64)
    iny
    lda (ptr0),y
    sta tmp7                ; len16  (len16*16 + 1)
    iny
    lda (ptr0),y
    sta m2                  ; bits 0..3 base DMC rate, bit 7 suppress, bit 6 layer
    and #$0F
    ; Pitch-shift DMC rate +/- 1..2 steps around VM ref freq 20 (clamped 0..15).
    ldx tmp2
    cpx #12
    bcs @df1
    sec
    sbc #2
    jmp @dfclamp
@df1:
    cpx #17
    bcs @df2
    sec
    sbc #1
    jmp @dfclamp
@df2:
    cpx #24
    bcc @dfclamp
    cpx #29
    bcs @df3
    clc
    adc #1
    jmp @dfclamp
@df3:
    clc
    adc #2
@dfclamp:
    ora #0                  ; refresh N flag from A (cpx/bcc may leave N=1)
    bpl @df_lo
    lda #0
@df_lo:
    cmp #16
    bcc @df_ok
    lda #15
@df_ok:
    pha
    lda #$0F
    sta $4015               ; stop previous DMC cleanly before switching bank
    lda tmp5
    ora #ROM
    sta shC
    sta MMC5_BANKC          ; dedicated DPCM window ($C000-$DFFF)
    pla
    sta $4010               ; rate index (no IRQ, no loop)
    lda #$40
    sta $4011               ; center 7-bit DAC level
    lda tmp6
    sta $4012
    lda tmp7
    sta $4013
    lda #$1F
    sta $4015               ; start DMC DMA playback
    lda #1
    sta dpcm_active
    lda tmp4
    sta dpcm_ch
    lda m2
    bmi @done               ; bit 7: pure DPCM, suppress synth
    and #$40
    beq @dpcm_done
    lda tmp3
    cmp #8
    bcc @dpcm_done
    lsr tmp3                ; bit 6: layer softer synth beneath DPCM
@dpcm_done:
    lda DIR_SFX
    sta ptr0
    lda DIR_SFX+1
    sta ptr0+1
@find:
    ldy #0
    lda (ptr0),y
    cmp #$FF
    beq @done
    cmp m1
    beq @found
    lda ptr0
    clc
    adc #5
    sta ptr0
    bcc @find
    inc ptr0+1
    bne @find
@done:
    rts
@found:
    iny
    lda (ptr0),y
    sta tmp5                ; note0 + 32 (or script flags)
    iny
    lda (ptr0),y
    sta tmp6                ; dur (frames, 2..28) or >= $80 for scripted/layered
    iny
    lda (ptr0),y
    sta tmp7                ; signed timer sweep per frame (or script addr lo)
    iny
    lda (ptr0),y
    sta m2                  ; flags (or script addr hi)
    lda tmp6
    bpl @simple
    jmp sfx_start_script
@simple:
    ; effective NES loudness v = (min(vol,63) * gain) >> 6, halved if soft, capped at 11
    lda tmp3
    cmp #64
    bcc @vc
    lda #63
@vc:
    sta $5205
    lda m2
    and #$0F
    sta $5206
    lda $5205
    sta m2+1
    lda $5206
    asl m2+1
    rol a
    asl m2+1
    rol a
    tay
    lda m2
    and #$30
    cmp #$30
    tya
    bne @nosoft
    lsr a
@nosoft:
    cmp #12
    bcc @vcap
    lda #11
@vcap:
    beq @done               ; too quiet: stay silent
    sta tmp3
    ; note = clamp(note0 + 32 + min(freq, 39) - 32, 0, 71)
    lda tmp2
    cmp #40
    bcc @fc
    lda #39
@fc:
    clc
    adc tmp5
    sec
    sbc #32
    bcs @nlo
    lda #0
@nlo:
    cmp #72
    bcc @nhi
    lda #71
@nhi:
    sta tmp2
    ; timbre 3 = triangle (if v >= 3; very quiet falls back to 50% pulse an octave down)
    lda m2
    and #$C0
    cmp #$C0
    bne @pulse
    lda tmp3
    cmp #3
    bcs @tri
    lda tmp2
    sec
    sbc #12
    bcs @qok
    lda #0
@qok:
    sta tmp2
    lda m2
    and #$3F
    ora #$80
    sta m2
    bne @pulse
@tri:
    lda sfx_t_dur
    beq @tri_go
    lda sfx_t_ch
    cmp tmp4
    beq @tri_go
    lda tmp3
    cmp sfx_t_v
    bcs @tri_go
    rts
@tri_go:
    ldx tmp2
    lda sfx_tlo,x
    sta tmp0
    lda sfx_thi,x
    sta tmp1
    inc sfx_lock
    lda tmp6
    sta sfx_t_dur
    lda tmp3
    sta sfx_t_v
    lda tmp0
    sta sfx_t_tlo
    sta $400A
    lda tmp1
    sta sfx_t_thi
    ora #$08
    sta $400B
    lda tmp7
    sta sfx_t_sw
    lda tmp4
    sta sfx_t_ch
    lda #$FF
    sta $4008
    dec sfx_lock
    rts
@pulse:
    lda sfx_p_dur
    beq @p_go
    lda sfx_p_ch
    cmp tmp4
    beq @p_go
    lda sfx_p_v
    lsr a
    lsr a
    lsr a
    lsr a
    cmp tmp3
    beq @p_go
    bcc @p_go
    rts
@p_go:
    lda tmp3
    asl a
    asl a
    asl a
    asl a
    sta tmp5                ; 4.4 initial volume
    sta $5205
    ldx tmp6
    lda sfx_rcp,x
    sta $5206
    lda $5206
    sta m2+1                ; linear decay step = (v44 * rcp[dur]) >> 8
    lda m2
    and #$30
    beq @dec_fast
    cmp #$20
    beq @dec_sust
    bne @dec_chk
@dec_fast:
    asl m2+1
    bcc @dec_chk
    lda #$FF
    sta m2+1
    bne @dec_ok
@dec_sust:
    lsr m2+1
    jmp @dec_ok
@dec_chk:
    lda m2+1
    bne @dec_ok
    inc m2+1
@dec_ok:
    lda m2
    and #$C0
    ora #$30
    sta ptr0                ; duty | $30
    ldx tmp2
    lda sfx_tlo,x
    sta tmp0
    lda sfx_thi,x
    sta tmp1
    inc sfx_lock
    lda tmp6
    sta sfx_p_dur
    lda tmp5
    sta sfx_p_v
    lda m2+1
    sta sfx_p_step
    lda ptr0
    sta sfx_p_duty
    ora tmp3
    sta $4000
    lda tmp0
    sta sfx_p_tlo
    sta $4002
    lda tmp1
    sta sfx_p_thi
    ora #$08
    sta $4003
    lda tmp7
    sta sfx_p_sw
    lda tmp4
    sta sfx_p_ch
    dec sfx_lock
    rts

; perceptual volume table for scripted/layered SFX (indexed by min(vol,63) >> 2)
; vol 1..3 -> silent; vol 15..20 -> crisp 7..9; vol 63 -> 15
sfx_vol_lut:
    .byte 0, 3, 5, 7, 8, 9, 10, 11, 11, 12, 13, 13, 14, 14, 15, 15

; start a scripted ($80) or one-shot layered ($C0) SFX from DIR_BANK
; tmp2=freq, tmp3=vol, tmp4=ch, tmp6=mode($80/$C0), tmp7=addr_lo, m2=addr_hi
sfx_start_script:
    lda tmp3
    cmp #64
    bcc @vc
    lda #63
@vc:
    lsr a
    lsr a
    tax
    lda sfx_vol_lut,x
    beq @srts               ; vol 1..3: stay silent
    sta tmp3                ; perceptual loudness 1..15
    lda tmp2
    cmp #40
    bcc @fc
    lda #39
@fc:
    sta tmp2
    ; one-shot ($C0): execute instant layered triggers without killing an active sequence
    lda tmp6
    and #$40
    bne @oneshot
    ; full sequence: don't cut off a louder sequence on another VM channel
    lda sfx_seq_dur
    beq @seq_go
    lda sfx_seq_ch
    cmp tmp4
    beq @seq_go
    lda tmp3
    cmp sfx_seq_vol
    bcs @seq_go
@srts:
    rts
@seq_go:
    inc sfx_lock
    lda #0
    sta sfx_oneshot
    lda tmp7
    sta sfx_seq_ptr
    lda m2
    sta sfx_seq_ptr+1
    lda tmp2
    sta sfx_seq_freq
    lda tmp3
    sta sfx_seq_vol
    lda tmp4
    sta sfx_seq_ch
    lda #1
    sta sfx_seq_dur
    jsr sfx_seq_run         ; execute frame-0 commands immediately (DIR_BANK is mapped)
    dec sfx_lock
    rts
@oneshot:
    inc sfx_lock
    ; save active sequence context on stack so one-shot never disturbs it
    lda sfx_seq_ptr
    pha
    lda sfx_seq_ptr+1
    pha
    lda sfx_seq_freq
    pha
    lda sfx_seq_vol
    pha
    lda sfx_seq_ch
    pha
    lda sfx_seq_dur
    pha
    lda #1
    sta sfx_oneshot
    lda tmp7
    sta sfx_seq_ptr
    lda m2
    sta sfx_seq_ptr+1
    lda tmp2
    sta sfx_seq_freq
    lda tmp3
    sta sfx_seq_vol
    lda tmp4
    sta sfx_seq_ch
    jsr sfx_seq_run
    lda #0
    sta sfx_oneshot
    pla
    sta sfx_seq_dur
    pla
    sta sfx_seq_ch
    pla
    sta sfx_seq_vol
    pla
    sta sfx_seq_freq
    pla
    sta sfx_seq_ptr+1
    pla
    sta sfx_seq_ptr
    dec sfx_lock
    rts

; compute A = (sfx_seq_vol * A + 8) >> 4  (A = 0..15, NMI-safe, no $5205)
sfx_scale_v:
    sta sfx_tmp
    lda #0
    ldx #4
@lp:
    lsr sfx_tmp
    bcc @no
    clc
    adc sfx_seq_vol
@no:
    lsr a
    dex
    bne @lp
    adc #0
    cmp #16
    bcc @ok
    lda #15
@ok:
    rts

; compute clamped note index X = clamp(sfx_seq_freq + A - 32, 0, 71)
sfx_calc_note:
    clc
    adc sfx_seq_freq
    sec
    sbc #32
    bcs @nlo
    lda #0
@nlo:
    cmp #72
    bcc @nhi
    lda #71
@nhi:
    tax
    rts

; advance sfx_seq_ptr by Y bytes (Y >= 1)
sfx_seq_adv:
    tya
    clc
    adc sfx_seq_ptr
    sta sfx_seq_ptr
    bcc @r
    inc sfx_seq_ptr+1
@r:
    rts

; execute commands from (sfx_seq_ptr) in DIR_BANK until WAIT (1..127) or END (0).
; NMI-safe: touches only sfx_* vars, A, X, Y (DIR_BANK must be mapped at $A000).
sfx_seq_run:
@cmd:
    ldy #0
    lda (sfx_seq_ptr),y
    bne @not_end
    sta sfx_seq_dur
    rts
@not_end:
    bmi @op
    ; 1..127: WAIT N frames
    sta sfx_seq_dur
    ldy #1
    jmp sfx_seq_adv
@op:
    cmp #$80
    bne @chk81
    jmp @op_tri
@chk81:
    cmp #$81
    bne @chk82
    jmp @op_noise
@chk82:
    cmp #$82
    bne @chk83
    jmp @op_pulse
@chk83:
    cmp #$83
    bne @chk84
    jmp @op_mod_n
@chk84:
    cmp #$84
    bne @chk85
    jmp @op_mod_t
@chk85:
    cmp #$85
    bne @chk86
    jmp @op_mod_p
@chk86:
    cmp #$86
    bne @chk87
    jmp @op_n_vol
@chk87:
    cmp #$87
    bne @bad
    jmp @op_p_vol
@bad:
    lda #0
    sta sfx_seq_dur
    rts

; $80 TRI: note0+32, dur, sweep_s8
@op_tri:
    lda sfx_oneshot
    beq @t_go
    lda sfx_t_dur
    beq @t_go
    lda sfx_t_ch
    cmp sfx_seq_ch
    beq @t_go
    lda sfx_seq_vol
    cmp sfx_t_v
    bcc @t_skip
@t_go:
    ldy #1
    lda (sfx_seq_ptr),y
    jsr sfx_calc_note       ; X = note 0..71
    ldy #2
    lda (sfx_seq_ptr),y
    sta sfx_t_dur
    ldy #3
    lda (sfx_seq_ptr),y
    sta sfx_t_sw
    lda sfx_seq_vol
    sta sfx_t_v
    lda sfx_seq_ch
    sta sfx_t_ch
    lda sfx_tlo,x
    sta sfx_t_tlo
    sta $400A
    lda sfx_thi,x
    sta sfx_t_thi
    ora #$08
    sta $400B
    lda #$FF
    sta $4008
@t_skip:
    ldy #4
    jsr sfx_seq_adv
    jmp @cmd

; $81 NOISE: per44, psw_s8, mode_flags($80=short,$01=freq-scale), dur, vscale, vstep_s8
@op_noise:
    ldy #5
    lda (sfx_seq_ptr),y
    jsr sfx_scale_v
    bne @n_nz
    jmp @n_skip
@n_nz:
    sta sfx_tmp2            ; scaled initial vol 1..15
    lda sfx_oneshot
    beq @n_go
    lda sfx_n_dur
    beq @n_go
    lda sfx_n_ch
    cmp sfx_seq_ch
    beq @n_go
    lda sfx_n_v
    lsr a
    lsr a
    lsr a
    lsr a
    cmp sfx_tmp2
    beq @n_go
    bcc @n_go
    jmp @n_skip
@n_go:
    ldy #1
    lda (sfx_seq_ptr),y
    sta sfx_tmp             ; base per44
    ldy #3
    lda (sfx_seq_ptr),y
    pha
    and #$80
    sta sfx_n_mode
    pla
    and #$01
    beq @n_pok
    ; shift period by ((22 - sfx_seq_freq) >> 2) << 4
    lda #22
    sec
    sbc sfx_seq_freq
    asl a                   ; signed * 4 (= (diff >> 2) << 4)
    asl a
    and #$F0
    bmi @n_pneg
    clc
    adc sfx_tmp
    bcc @n_pset
    lda #$F0
    bne @n_pset
@n_pneg:
    clc
    adc sfx_tmp
    bcs @n_pset
    lda #0
@n_pset:
    sta sfx_tmp
@n_pok:
    lda sfx_tmp
    sta sfx_n_per
    lsr a
    lsr a
    lsr a
    lsr a
    ora sfx_n_mode
    sta $400E
    ldy #2
    lda (sfx_seq_ptr),y
    sta sfx_n_psw
    ldy #4
    lda (sfx_seq_ptr),y
    sta sfx_n_dur
    ldy #6
    lda (sfx_seq_ptr),y
    sta sfx_n_step
    lda sfx_seq_ch
    sta sfx_n_ch
    lda sfx_tmp2
    ora #$30
    sta $400C
    lda sfx_tmp2
    asl a
    asl a
    asl a
    asl a
    sta sfx_n_v
    lda #$08
    sta $400F
@n_skip:
    ldy #7
    jsr sfx_seq_adv
    jmp @cmd

; $82 PULSE: note0+32, dur, sweep_s8, duty_flags, vscale, vstep_s8
@op_pulse:
    ldy #5
    lda (sfx_seq_ptr),y
    jsr sfx_scale_v
    bne @p_nz
    jmp @p_skip
@p_nz:
    sta sfx_tmp2            ; scaled initial vol 1..15
    lda sfx_oneshot
    beq @p_go
    lda sfx_p_dur
    beq @p_go
    lda sfx_p_ch
    cmp sfx_seq_ch
    beq @p_go
    lda sfx_p_v
    lsr a
    lsr a
    lsr a
    lsr a
    cmp sfx_tmp2
    beq @p_go
    bcc @p_go
    jmp @p_skip
@p_go:
    ldy #1
    lda (sfx_seq_ptr),y
    jsr sfx_calc_note       ; X = note 0..71
    ldy #2
    lda (sfx_seq_ptr),y
    sta sfx_p_dur
    ldy #3
    lda (sfx_seq_ptr),y
    sta sfx_p_sw
    ldy #4
    lda (sfx_seq_ptr),y
    sta sfx_p_duty
    and #$F0
    ora sfx_tmp2
    sta $4000
    ldy #6
    lda (sfx_seq_ptr),y
    sta sfx_p_step
    lda sfx_tmp2
    asl a
    asl a
    asl a
    asl a
    sta sfx_p_v
    lda sfx_tlo,x
    sta sfx_p_tlo
    sta $4002
    lda sfx_thi,x
    sta sfx_p_thi
    ora #$08
    sta $4003
    lda sfx_seq_ch
    sta sfx_p_ch
@p_skip:
    ldy #7
    jsr sfx_seq_adv
    jmp @cmd

; $83 MOD_NOISE: mode_or_ff, per44_or_ff, psw_s8, vstep_s8
@op_mod_n:
    lda #0
    sta sfx_tmp             ; dirty flag for $400E
    ldy #1
    lda (sfx_seq_ptr),y
    cmp #$FF
    beq @mn_p
    and #$80
    sta sfx_n_mode
    inc sfx_tmp
@mn_p:
    ldy #2
    lda (sfx_seq_ptr),y
    cmp #$FF
    beq @mn_w
    sta sfx_n_per
    inc sfx_tmp
@mn_w:
    lda sfx_tmp
    beq @mn_sw
    lda sfx_n_per
    lsr a
    lsr a
    lsr a
    lsr a
    ora sfx_n_mode
    sta $400E
@mn_sw:
    ldy #3
    lda (sfx_seq_ptr),y
    sta sfx_n_psw
    ldy #4
    lda (sfx_seq_ptr),y
    sta sfx_n_step
    ldy #5
    jsr sfx_seq_adv
    jmp @cmd

; $84 MOD_TRI: sweep_s8
@op_mod_t:
    ldy #1
    lda (sfx_seq_ptr),y
    sta sfx_t_sw
    ldy #2
    jsr sfx_seq_adv
    jmp @cmd

; $85 MOD_PULSE: sweep_s8, vstep_s8
@op_mod_p:
    ldy #1
    lda (sfx_seq_ptr),y
    sta sfx_p_sw
    ldy #2
    lda (sfx_seq_ptr),y
    sta sfx_p_step
    ldy #3
    jsr sfx_seq_adv
    jmp @cmd

; $86 NOISE_VOL: vscale, vstep_s8
@op_n_vol:
    ldy #1
    lda (sfx_seq_ptr),y
    jsr sfx_scale_v
    sta sfx_tmp2
    ora #$30
    sta $400C
    lda sfx_tmp2
    asl a
    asl a
    asl a
    asl a
    sta sfx_n_v
    ldy #2
    lda (sfx_seq_ptr),y
    sta sfx_n_step
    ldy #3
    jsr sfx_seq_adv
    jmp @cmd

; $87 PULSE_VOL: vscale, vstep_s8 (smooth volume change without $4003 phase reset)
@op_p_vol:
    ldy #1
    lda (sfx_seq_ptr),y
    jsr sfx_scale_v
    sta sfx_tmp2
    lda sfx_p_duty
    and #$F0
    ora sfx_tmp2
    sta $4000
    lda sfx_tmp2
    asl a
    asl a
    asl a
    asl a
    sta sfx_p_v
    ldy #2
    lda (sfx_seq_ptr),y
    sta sfx_p_step
    ldy #3
    jsr sfx_seq_adv
    jmp @cmd

; release Pulse 1 ($4000-$4003) back to music ch 2 if active, else silence
sfx_p_release:
    lda snd_on
    beq @psil
    lda snd_vol+2
    beq @psil
    lsr a
    lsr a
    ora #$B0
    sta $4000
    lda snd_m2_lo
    sta $4002
    lda snd_m2_hi
    sta $4003
    rts
@psil:
    lda #$30
    sta $4000
    rts

; 60 Hz SFX envelope, pitch-sweep & sequencer tick (called from NMI; touches no main tmp/multiplier)
util_sfx_frame:
    lda sfx_lock
    beq @run
    rts
@run:
    ; ---- scripted SFX sequencer (reads DIR_BANK at $A000; NMI restores shA)
    lda sfx_seq_dur
    beq @p_tick
    dec sfx_seq_dur
    bne @p_tick
    lda #ROM|DIR_BANK
    sta MMC5_BANKA
    jsr sfx_seq_run
    ; ---- pulse voice ($4000-$4003)
@p_tick:
    lda sfx_p_dur
    bne @p_act
    jmp @tri_tick
@p_act:
    dec sfx_p_dur
    bne @p_step
    jsr sfx_p_release
    jmp @tri_tick
@p_step:
    lda sfx_p_duty
    and #$01
    bne @p_signed_v
    lda sfx_p_v
    sec
    sbc sfx_p_step
    bcs @p_vok
    lda #0
    beq @p_vok
@p_signed_v:
    lda sfx_p_step
    bmi @p_vdec
    clc
    adc sfx_p_v
    bcc @p_vok
    lda #$F0
    bne @p_vok
@p_vdec:
    clc
    adc sfx_p_v
    bcs @p_vok
    lda #0
@p_vok:
    sta sfx_p_v
    lsr a
    lsr a
    lsr a
    lsr a
    sta sfx_tmp
    lda sfx_p_duty
    and #$F0
    ora sfx_tmp
    sta $4000
    lda sfx_p_sw
    beq @p_vib
    bmi @p_neg
    clc
    adc sfx_p_tlo
    sta sfx_p_tlo
    bcc @p_wlo
    inc sfx_p_thi
    lda sfx_p_thi
    cmp #8
    bcc @p_whi
    lda #$FF
    sta sfx_p_tlo
    lda #7
    sta sfx_p_thi
    bne @p_whi
@p_neg:
    clc
    adc sfx_p_tlo
    sta sfx_p_tlo
    bcs @p_chkmin
    lda sfx_p_thi
    beq @p_clampmin
    dec sfx_p_thi
    lda sfx_p_thi
    bne @p_whi
    lda sfx_p_tlo
    cmp #8
    bcs @p_whi
    lda #8
    sta sfx_p_tlo
    bne @p_whi
@p_chkmin:
    lda sfx_p_thi
    bne @p_wlo
    lda sfx_p_tlo
    cmp #8
    bcs @p_wlo
@p_clampmin:
    lda #8
    sta sfx_p_tlo
    lda #0
    cmp sfx_p_thi
    sta sfx_p_thi
    beq @p_wlo
@p_whi:
    lda sfx_p_tlo
    sta $4002
    lda sfx_p_thi
    ora #$08
    sta $4003
    jmp @tri_tick
@p_wlo:
    lda sfx_p_tlo
    sta $4002
@p_vib:
    lda sfx_p_duty
    and #$06
    beq @tri_tick
    sta sfx_tmp2            ; 2=subtle(+3), 4=wide(+12), 6=trill(+22, faster)
    lda sfx_p_tlo
    sta sfx_tmp
    lda sfx_tmp2
    cmp #$06
    beq @p_vib_trill
    lda nmi_count
    and #$02
    beq @p_vib_norm
    lda sfx_tmp2
    cmp #$04
    beq @p_vib_wide
    lda sfx_tmp
    clc
    adc #3
    bcc @p_vib_w
    lda #$FF
    bne @p_vib_w
@p_vib_wide:
    lda sfx_tmp
    clc
    adc #12
    bcc @p_vib_w
    lda #$FF
    bne @p_vib_w
@p_vib_trill:
    lda nmi_count
    and #$01
    beq @p_vib_norm
    lda sfx_tmp
    clc
    adc #22
    bcc @p_vib_w
    lda #$FF
    bne @p_vib_w
@p_vib_norm:
    lda sfx_tmp
@p_vib_w:
    sta $4002
    ; ---- triangle voice ($4008-$400B)
@tri_tick:
    lda sfx_t_dur
    bne @t_act
    jmp @noise_tick
@t_act:
    dec sfx_t_dur
    bne @t_step
    lda #0
    sta $4008
    sta $400B
    jmp @noise_tick
@t_step:
    lda sfx_t_sw
    beq @noise_tick
    bmi @t_neg
    clc
    adc sfx_t_tlo
    sta sfx_t_tlo
    bcc @t_wlo
    inc sfx_t_thi
    lda sfx_t_thi
    cmp #8
    bcc @t_whi
    lda #$FF
    sta sfx_t_tlo
    lda #7
    sta sfx_t_thi
    bne @t_whi
@t_neg:
    clc
    adc sfx_t_tlo
    sta sfx_t_tlo
    bcs @t_chkmin
    lda sfx_t_thi
    beq @t_clampmin
    dec sfx_t_thi
    lda sfx_t_thi
    bne @t_whi
    lda sfx_t_tlo
    cmp #8
    bcs @t_whi
    lda #8
    sta sfx_t_tlo
    bne @t_whi
@t_chkmin:
    lda sfx_t_thi
    bne @t_wlo
    lda sfx_t_tlo
    cmp #8
    bcs @t_wlo
@t_clampmin:
    lda #8
    sta sfx_t_tlo
    lda #0
    cmp sfx_t_thi
    sta sfx_t_thi
    beq @t_wlo
@t_whi:
    lda sfx_t_tlo
    sta $400A
    lda sfx_t_thi
    ora #$08
    sta $400B
    jmp @noise_tick
@t_wlo:
    lda sfx_t_tlo
    sta $400A
    ; ---- noise voice ($400C-$400F)
@noise_tick:
    lda sfx_n_dur
    bne @n_act
    rts
@n_act:
    dec sfx_n_dur
    bne @n_step
    lda #$30
    sta $400C
    rts
@n_step:
    lda sfx_n_step
    beq @n_per
    bmi @n_vdec
    clc
    adc sfx_n_v
    bcc @n_vok
    lda #$F0
    bne @n_vok
@n_vdec:
    clc
    adc sfx_n_v
    bcs @n_vok
    lda #0
@n_vok:
    sta sfx_n_v
    lsr a
    lsr a
    lsr a
    lsr a
    ora #$30
    sta $400C
@n_per:
    lda sfx_n_psw
    beq @done
    lda sfx_n_per
    and #$F0
    sta sfx_tmp
    lda sfx_n_psw
    bmi @n_pdec
    clc
    adc sfx_n_per
    bcc @n_pok
    lda #$F0
    bne @n_pok
@n_pdec:
    clc
    adc sfx_n_per
    bcs @n_pok
    lda #0
@n_pok:
    sta sfx_n_per
    and #$F0
    cmp sfx_tmp
    beq @done
    lsr a
    lsr a
    lsr a
    lsr a
    ora sfx_n_mode
    sta $400E
@done:
    rts

util_set_tile_banks:
    lda front
    sta sh6
    sta MMC5_BANK6
    ldx #39                 ; six parts of the map at once
    lda shown_pt
    beq @one
@zero:
    lda TILEPAL+0,x
    and #$C0
    sta TILEPAL+0,x
    lda TILEPAL+40,x
    and #$C0
    sta TILEPAL+40,x
    lda TILEPAL+80,x
    and #$C0
    sta TILEPAL+80,x
    lda TILEPAL+120,x
    and #$C0
    sta TILEPAL+120,x
    lda TILEPAL+160,x
    and #$C0
    sta TILEPAL+160,x
    lda TILEPAL+200,x
    and #$C0
    sta TILEPAL+200,x
    dex
    bpl @zero
    jmp map_work
@one:
@o:
    lda TILEPAL+0,x
    ora #1
    sta TILEPAL+0,x
    lda TILEPAL+40,x
    ora #1
    sta TILEPAL+40,x
    lda TILEPAL+80,x
    ora #1
    sta TILEPAL+80,x
    lda TILEPAL+120,x
    ora #1
    sta TILEPAL+120,x
    lda TILEPAL+160,x
    ora #1
    sta TILEPAL+160,x
    lda TILEPAL+200,x
    ora #1
    sta TILEPAL+200,x
    dex
    bpl @o
    jmp map_work

; NES colours of palette pal_req -> pal_next (shown at the flip)
util_load_palette:
    jsr map_pal
    lda pal_req             ; block: plans, then 32 palettes x 16 colours at +32
    and #31
    sta pal_idx             ; the palette on screen from this flip
    sta ptr0+1
    lda #0
    lsr ptr0+1
    ror a
    lsr ptr0+1
    ror a
    lsr ptr0+1
    ror a
    lsr ptr0+1
    ror a                   ; ptr0+1:A = palette x 16
    clc
    adc #32
    bcc @a
    inc ptr0+1
@a:
    clc
    adc pal_lo
    sta ptr0
    lda ptr0+1
    adc pal_hi
    sta ptr0+1
    ldy #15
@c:
    lda (ptr0),y
    sta pal_next,y
    dey
    bpl @c
    lda #$FF
    sta pal_req
    lda #1
    sta pal_pend
    rts

; op_display pacing: returns C=1 to show this frame, C=0 to drop it
util_display_pace:
    lda #0
    sta var_lo+VAR_COUNTER
    sta var_hi+VAR_COUNTER
    lda var_lo+VAR_PAUSE
    bne @paced
    lda nmi_count
    sta deadline
    jmp @shownow
@paced:
    cmp #80
    bcc @pc
    lda #80
@pc:
    sta tmp0
    asl a
    asl a
    clc
    adc tmp0
    sta tmp0
    lda #0
    rol a
    sta tmp1
    lda tmp0
    clc
    adc dfrac
    sta tmp0
    bcc @pf
    inc tmp1
@pf:
    and #3
    sta dfrac
    lsr tmp1
    ror tmp0
    lsr tmp1
    ror tmp0
    lda deadline
    clc
    adc tmp0
    sta deadline
@early:
    lda deadline
    sec
    sbc nmi_count
    beq @due
    bpl @early
    cmp #$C4
    bcs @due
    lda nmi_count
    sta deadline
@due:
    lda pace_off
    bne @shownow
    lda drops
    cmp #MAX_DROPS
    bcs @show_resync        ; MAX_DROPS safety valve: show anyway, resync
    lda up_state
    ora flip_pend
    bne @drop               ; upload busy / flip pending: drop
    lda deadline
    sec
    sbc nmi_count           ; A = deadline - nmi_count (0 = on time)
    beq @shownow            ; on time: show
    cmp #$FE                ; $FE/$FF = 1-2 NTSC frames behind
    bcs @show_resync        ; tolerate slight lateness: show, resync
    jmp @dodrop             ; 3+ frames behind: drop without waiting
@drop:
    lda pwait               ; wait up to PACE_WAIT NMIs for in-flight upload
    cmp #PACE_WAIT
    bcs @dodrop
    inc pwait
    lda nmi_count
@pw:
    cmp nmi_count
    beq @pw
    lda up_state
    ora flip_pend
    bne @drop
    beq @show_resync        ; waited NMI(s): resync deadline to nmi_count
@dodrop:
    lda #0
    sta pwait
    inc drops
    ; the front page keeps the dead frame's pending state; discard it so
    ; before_write never materialises a frame that was never shown. Keep it
    ; while another page still waits to copy from this one: that copy must
    ; see the frame as it was drawn. (Page 0 is never deferred, so for it
    ; this is a no-op.)
    ldy #0
@g:
    cpy front
    beq @skip
    lda pkind,y
    cmp #2
    bne @skip
    lda pfa,y
    cmp front
    bne @skip
    jmp @keep              ; referenced: leave the pending state alone
@skip:
    iny
    cpy #4
    bcc @g
    ldx front              ; unreferenced: drop the dead frame
    lda #0
    sta pkind,x
    sta pend_lo,x
    sta pend_hi,x
    sta pscroll,x
@keep:
    clc
    rts
@show_resync:
    lda nmi_count           ; show anyway, then resync: without this the
    sta deadline            ; deadline stays behind and the next frames'
    jmp @shownow            ; deadlines are late too -> burst of drops
@shownow:
    lda #0
    sta drops
    sta pwait
    sec
    rts

; op_display post-idle preparation (runs once per displayed frame inside util bank)
util_display_prep:
    lda pal_req
    cmp #$FF
    beq @nopal
    jsr util_load_palette
@nopal:
    ; check subtitle on front page
    ldx front
    lda psub_lo,x
    cmp cur_sub
    bne @snew
    lda psub_hi,x
    cmp cur_sub+1
    bne @snew
    cmp #$FF
    beq @sdone
    lda psub_x,x
    cmp cur_sub+2
    bne @snew
    lda psub_y,x
    cmp cur_sub+3
    bne @snew
    lda psub_c,x
    cmp cur_sub+4
    beq @sdone
@snew:
    lda psub_lo,x
    sta cur_sub
    lda psub_hi,x
    sta cur_sub+1
    lda psub_x,x
    sta cur_sub+2
    lda psub_y,x
    sta cur_sub+3
    lda psub_c,x
    sta cur_sub+4
    lda cur_sub+1
    cmp #$FF
    bne @sbuild
    lda #0
    sta spr_next
    beq @sdone
@sbuild:
    jsr util_build_sub
    jsr map_work
    lda #1
    sta sub_pend
    sta spr_next
@sdone:
    jsr util_set_tile_banks
    lda shown_pt
    eor #1
    tax
    lda hsrc,x
    cmp front
    beq @same2
    lda #$FF
    ldy #5
@fa:
    sta up_chunks,y
    dey
    bpl @fa
    bmi @rows
@same2:
    ldy #0
    cpx #0
    beq @cp
    ldy #6
@cp:
    ldx #0
@cpl:
    lda hchg,y
    sta up_chunks,x
    iny
    inx
    cpx #6
    bne @cpl
    lda shown_pt
    eor #1
    tax
@rows:
    lda front
    sta hsrc,x
    ldy #0
    cpx #0
    beq @zh
    ldy #6
@zh:
    lda #0
    ldx #5
@zl:
    sta hchg,y
    iny
    dex
    bpl @zl
    sta up_next
    lda front
    sta up_page
    lda dpcm_active         ; $C000 is the sample's while it plays: send all,
    beq @filter             ; and the shadows go stale
    lda $4015
    and #$10
    bne @playing
    sta dpcm_active         ; it has ended since
    beq @filter
@playing:
    lda shown_pt
    eor #1
    beq @st0
    lda #6
@st0:
    tay
    ldx #0
@stl:
    lda up_chunks,x
    ora sh_stale,y
    sta sh_stale,y
    iny
    inx
    cpx #6
    bne @stl
    beq @sf_go
@filter:
    lda front               ; the page to send at $6000
    sta sh6
    sta MMC5_BANK6
    jsr util_shadow_filter
    jsr map_work
    lda sub_pend
    ora tmp3
    bne @sf_go
    sta up_state
    lda #1
    sta flip_pend
    rts
@sf_go:
    lda #1
    sta up_state
    rts

util_shadow_filter:
    lda shA
    pha
    lda shC
    pha
    lda #ROM|(UPLOAD_BANK+3)
    sta shA
    sta MMC5_BANKA
    lda shown_pt
    eor #1
    tax
    clc
    adc #4
    sta shC
    sta MMC5_BANKC
    jsr up3_filter
    pla
    sta shC
    sta MMC5_BANKC
    pla
    sta shA
    sta MMC5_BANKA
    rts


; joypad -> the engine's input variables (called from fixed read_input stub)
util_read_input:
    lda #0
    sta tmp0
    ldx #0
    ldy #0
    lda joy
    and #$01
    beq @nr
    ldx #1
    lda tmp0
    ora #1
    sta tmp0
@nr:
    lda joy
    and #$02
    beq @nl
    ldx #$FF
    lda tmp0
    ora #2
    sta tmp0
@nl:
    lda joy
    and #$04
    beq @nd
    ldy #1
    lda tmp0
    ora #4
    sta tmp0
@nd:
    lda joy
    and #$48
    beq @nu
    ldy #$FF
@nu:
    stx var_lo+VAR_LEFTRIGHT
    txa
    jsr sext
    sta var_hi+VAR_LEFTRIGHT
    sty var_lo+VAR_UPDOWN
    sty var_lo+VAR_JUMPDOWN
    tya
    jsr sext
    sta var_hi+VAR_UPDOWN
    sta var_hi+VAR_JUMPDOWN
    cpy #$FF
    bne @nj
    lda tmp0
    ora #8
    sta tmp0
@nj:
    lda tmp0
    sta var_lo+VAR_POSMASK
    lda #0
    sta var_hi+VAR_POSMASK
    sta var_hi+VAR_ACTION
    sta var_hi+VAR_ACTMASK
    sta var_lo+VAR_ACTION
    lda joy
    and #$80
    beq @na
    lda #1
    sta var_lo+VAR_ACTION
    lda tmp0
    ora #$80
    sta tmp0
@na:
    lda tmp0
    sta var_lo+VAR_ACTMASK
    rts

; colour index (0-15) in A (or tmp2) -> plane bytes, c_fast (0..3 or $80), cpal, cnx.
; Position-independent so fill_polygon can call it directly at UTIL_A ($A000)!
util_color_planes_t2:
    lda tmp2
util_color_planes:
    sta cp_key
    tax
    lda lut,x
    and #$C0
    sta cpal
    lda lut,x
    and #3
    sta cpa
    lda lut2,x
    sta cpb
    lda #0
    sta c0
    sta c1
    sta co0
    sta co1
    lda cpa
    lsr a
    bcc @a0
    lda c0
    ora #$AA
    sta c0
    lda co0
    ora #$55
    sta co0
@a0:
    lda cpa
    and #2
    beq @a1
    lda c1
    ora #$AA
    sta c1
    lda co1
    ora #$55
    sta co1
@a1:
    lda cpb
    lsr a
    bcc @b0
    lda c0
    ora #$55
    sta c0
    lda co0
    ora #$AA
    sta co0
@b0:
    lda cpb
    and #2
    beq @b1
    lda c1
    ora #$55
    sta c1
    lda co1
    ora #$AA
    sta co1
@b1:
    lda c0
    sta ce0
    lda c1
    sta ce1
    lda cpa
    cmp cpb
    beq @cf_ok
    lda #$80
@cf_ok:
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

; tile palettes for a solid span on line 2 or 6 of its tile row (tpp set).
; Position-independent so core.s calls it directly at UTIL_A ($A000).
util_span_tpal:
    lda tx1
    cmp tx2
    bne @wide
    lda txt_any
    bne @one
    lda sx2
    sec
    sbc sx1
    cmp #3
    bcc @none
@one:
    ldy tx1
    sty tmp0
    bpl @go                 ; relative (position-independent at UTIL_A)
@wide:
    ldy tx1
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
@none:
    rts

; ---------------------------------------------------------------- bitmaps
; tmp2 = resource number. Converted bitmaps are pages already: copy to page 0.
util_load_bitmap:
    jsr map_dir
    lda bm_list
    sta ptr0
    lda bm_list+1
    sta ptr0+1
    ldy #0
@find:
    lda (ptr0),y
    cmp #$FF
    beq @none
    cmp tmp2
    beq @found
    iny
    iny
    bne @find
@none:
    rts
@found:
    lda #$FF                ; a backdrop: page 0 loses its subtitle
    sta psub_hi
    lda #0                  ; page 0 changes: copies of it are stale
    jsr touch_all
    jsr invalidate
    lda #$FF
    sta pdsrc
    iny
    lda (ptr0),y
    ora #ROM
    sta shA
    sta MMC5_BANKA
    lda #0
    sta sh6
    sta MMC5_BANK6
    ldx #0
@cp:
    lda $A000,x
    sta $6000,x
    lda $A100,x
    sta $6100,x
    lda $A200,x
    sta $6200,x
    lda $A300,x
    sta $6300,x
    lda $A400,x
    sta $6400,x
    lda $A500,x
    sta $6500,x
    lda $A600,x
    sta $6600,x
    lda $A700,x
    sta $6700,x
    lda $A800,x
    sta $6800,x
    lda $A900,x
    sta $6900,x
    lda $AA00,x
    sta $6A00,x
    lda $AB00,x
    sta $6B00,x
    lda $AC00,x
    sta $6C00,x
    lda $AD00,x
    sta $6D00,x
    lda $AE00,x
    sta $6E00,x
    lda $AF00,x             ; tile palette map
    sta $6F00,x
    inx
    bne @cp
    jmp map_work

; ---------------------------------------------------------------- text
; m1 = string id, txt_x = column (8 VM pixels), txt_y = VM line, color
util_find_string:           ; m1 = string id -> ptr1 = its text, carry clear if found
    jsr map_dir
    lda DIR_STRTAB
    sta ptr0
    lda DIR_STRTAB+1
    sta ptr0+1
    lda DIR_STRCOUNT
    sta tmp3
    lda DIR_STRCOUNT+1
    sta tmp4
@find:
    lda tmp3
    ora tmp4
    bne @look
    sec                     ; no such string
    rts
@look:
    ldy #0
    lda (ptr0),y
    cmp m1
    bne @next
    iny
    lda (ptr0),y
    cmp m1+1
    beq @got
@next:
    lda ptr0
    clc
    adc #4
    sta ptr0
    bcc @n2
    inc ptr0+1
@n2:
    lda tmp3
    bne @n3
    dec tmp4
@n3:
    dec tmp3
    jmp @find
@got:
    ldy #2
    lda (ptr0),y
    sta ptr1
    iny
    lda (ptr0),y
    sta ptr1+1
    clc
    rts

; m1 = string id: carry clear if it can be a subtitle (one line, SUB_MAX or fewer)
util_sub_ok:
    jsr util_find_string
    bcs @r
    ldy #0
@l:
    lda (ptr1),y
    beq @ok
    cmp #10
    beq @no
    iny
    cpy #SUB_MAX+1
    bcc @l
@no:
    sec
@r:
    rts
@ok:
    cpy #0                  ; empty: nothing to show either way
    beq @no
    clc
    rts

; cur_sub -> glyph-pair tiles at SUB_TILES and the next OAM page (both in
; page 0's bank), its colour in sub_col, oam_next set
util_build_sub:
    lda cur_sub
    sta m1
    lda cur_sub+1
    sta m1+1
    jsr util_find_string
    bcc @have
    lda #0
    sta spr_next
    rts
@have:
    ldy #0                  ; the text into stage (20 bytes: stage + xrec)
@cp:
    lda (ptr1),y
    sta stage,y
    beq @end
    iny
    cpy #SUB_MAX
    bcc @cp
    lda #0
    sta stage,y
@end:
    sty tmp5                ; length
    ; colour: the text colour's own NES colour in the palette shown with it
    ; (colour block +544: the part's 4 text colours, +548: their NES colour
    ; in each of the 32 palettes); another colour: its slot, as drawn
    jsr map_pal
    lda pal_lo
    clc
    adc #<544
    sta ptr0
    lda pal_hi
    adc #>544
    sta ptr0+1
    ldy #3
    lda cur_sub+4
@tc:
    cmp (ptr0),y
    beq @own
    dey
    bpl @tc
    ldx cur_sub+4
    lda lut,x
    and #3
    bne @col
    lda #$30                ; on the backdrop slot: white
    bne @scol
@col:
    sta tmp0
    lda lut,x
    lsr a
    lsr a
    lsr a
    lsr a
    and #$0C
    ora tmp0
    tax
    lda pal_pend
    beq @cur
    lda pal_next,x
    bne @scol
@cur:
    lda pal_cur,x
    jmp @scol
@own:
    sty tmp0                ; column, then + palette x 4 + 4
    lda pal_idx
    asl a
    asl a
    clc
    adc tmp0
    adc #4
    tay
    lda (ptr0),y
@scol:
    sta sub_col
    ; screen position
    lda cur_sub+3
    sta tmp0
    lda #0
    sta tmp1
    jsr scale_y
    lda tmp0
    clc
    adc #WIN_ROW*8-1
    sta tmp6                ; sprite Y
    lda cur_sub+2
    asl a
    asl a
    clc
    adc #WIN_COL*8
    sta tmp7                ; first sprite X
    lda #0                  ; page 0's bank at $6000
    sta sh6
    sta MMC5_BANK6
    lda oam_cur
    eor #1
    sta oam_next
    sta ptr0+1
    lda #0
    sta ptr0
    ; OAM: one sprite per pair of characters, the rest of the 8 hidden
    ldx #0                  ; sprite
    ldy #0
@oam:
    txa
    asl a
    cmp tmp5
    bcs @hide
    lda tmp6                ; OAM byte 0: Y
    sta (ptr0),y
    iny
    txa                     ; OAM byte 1: tile
    clc
    adc #SUB_TILE
    sta (ptr0),y
    iny
    lda #0                  ; OAM byte 2: attributes
    sta (ptr0),y
    iny
    txa                     ; OAM byte 3: X = first X + sprite * 8
    asl a
    asl a
    asl a
    clc
    adc tmp7
    sta (ptr0),y
    iny
    jmp @on
@hide:
    lda #$FF
    sta (ptr0),y
    iny
    iny
    iny
    iny
@on:
    inx
    cpx #8
    bne @oam
    ; tiles: pair k = characters 2k and 2k+1, rows 0-3, a shadow down-right
    ldx #0
@tile:
    stx tmp4
    txa
    asl a
    tay
    lda stage,y
    jsr @glyph
    sta tmp2                ; left glyph offset
    lda tmp5
    sec
    sbc #1
    sta tmp3
    cpy tmp3
    bcs @blank
    lda stage+1,y
    jsr @glyph
    jmp @right
@blank:
    lda #0                  ; space
@right:
    sta tmp3                ; right glyph offset
    lda tmp4
    asl a
    asl a
    asl a
    asl a
    tax                     ; tile byte offset
    ldy #0
@row:
    sty tmp1
    tya
    clc
    adc tmp2
    tay
    lda font,y
    and #$E0
    sta tmp0
    ldy tmp1
    tya
    clc
    adc tmp3
    tay
    lda font,y
    lsr a
    lsr a
    lsr a
    lsr a
    and #$0E
    ora tmp0
    sta SUB_TILES,x         ; plane 0
    ldy tmp1
    inx
    iny
    cpy #4
    bne @row
    lda #0
@z:
    sta SUB_TILES,x         ; rows 4-7 empty
    inx
    iny
    cpy #8
    bne @z
    ; plane 1: shadow = row above shifted right, where there is no text
    txa
    sec
    sbc #8
    tax                     ; back to row 0 of plane 0
    lda #0
    sta tmp0                ; previous row
    ldy #8
@sh:
    lda tmp0
    lsr a
    sta tmp1
    lda SUB_TILES,x
    sta tmp0
    eor #$FF
    and tmp1
    sta SUB_TILES+8,x
    inx
    dey
    bne @sh
    ldx tmp4
    inx
    txa
    asl a
    cmp tmp5
    bcs @done
    jmp @tile
@done:
    rts
@glyph:                     ; ASCII -> font offset (4 x glyph)
    cmp #'a'
    bcc @up
    cmp #'z'+1
    bcs @up
    sec
    sbc #32
@up:
    sec
    sbc #32
    cmp #64
    bcc @in
    lda #0
@in:
    asl a
    asl a
    rts

util_draw_string:
    jsr util_find_string
    bcc @got
    rts
@got:
    lda #ROM|UTIL_BANK      ; span's tables at $A000 (call_util maps the
    sta shA
    sta MMC5_BANKA          ; code banks back afterwards)
    lda color
    jsr color_planes
    lda #1
    sta txt_any
    lda #0
    sta mode
    sta txt_y+1
    lda txt_x               ; NES x = column * 4
    asl a
    asl a
    sta txt_x0
    sta txt_x
@ch:
    jsr map_dir             ; string lives in DIR_BANK at $A000-$BFFF
    ldy #0
    lda (ptr1),y
    bne @c1
    sty txt_any             ; (0) shapes claim tiles by the usual rule again
    rts
@c1:
    inc ptr1
    bne @c2
    inc ptr1+1
@c2:
    cmp #10
    bne @glyph
    lda txt_y
    clc
    adc #8
    sta txt_y
    lda txt_x0
    sta txt_x
    jmp @ch
@glyph:
    cmp #'a'
    bcc @upper
    cmp #'z'+1
    bcs @upper
    sec
    sbc #32
@upper:
    sec
    sbc #32
    cmp #64
    bcc @inset
    lda #0
@inset:
    asl a
    asl a
    sta tmp5                ; glyph offset
    lda txt_y
    sta tmp0
    lda #0
    sta tmp1
    jsr scale_y
    lda tmp0
    sta tmp6                ; screen line
    lda #ROM|UTIL_BANK      ; span's tables & util_span_tpal at $A000
    sta shA
    sta MMC5_BANKA
    ldx #0
@grow:
    stx tmp7
    txa
    clc
    adc tmp5
    tay
    lda font,y
    sta tmp3
    lda txt_x
    sta tmp4
    ldx #3
@gbit:
    asl tmp3
    bcc @gnext
    lda tmp4
    cmp #SCR_W
    bcs @gnext
    sta sx1
    sta sx2
    lda tmp6
    clc
    adc tmp7
    cmp #SCR_H
    bcs @gnext
    sta spy
    txa
    pha
    jsr span
    pla
    tax
@gnext:
    inc tmp4
    dex
    bne @gbit
    ldx tmp7
    inx
    cpx #4
    bne @grow
    lda txt_x
    clc
    adc #4
    sta txt_x
    jmp @ch

; lines dmin..dmax of the page at $6000 were drawn on: merge rchunk[rmin..rmax]
; into pdirty[sh6] and any pattern-table half holding sh6.
util_mark_dirty:
    lda dmax
    cmp dmin
    bcs @mdo                ; dmax >= dmin: something is dirty
    rts                     ; nothing dirty (kept short: @none is far away)
@mdo:
    lsr a
    lsr a
    lsr a
    sta tmp3                ; rmax (0..11)
    lda sh6
    beq @mp0                ; page 0: don't invalidate (see the row loop below)
    jsr invalidate          ; pages copied from sh6 go stale ($FF)
@mp0:
    ldx sh6
    lda page_off6,x
    sta tmp2                ; pdirty base for this page
    lda #0
    sta tmp4                ; bit 0: hsrc[0]==sh6, bit 1: hsrc[1]==sh6
    txa
    cmp hsrc
    bne @mh1
    inc tmp4
@mh1:
    cmp hsrc+1
    bne @mgo
    lda tmp4
    ora #2
    sta tmp4
@mgo:
    lda dmin
    lsr a
    lsr a
    lsr a
    tay                     ; r (rmin..rmax)
@mr:
    lda rchunk,y
    bne @mhit
    cpy tmp3                ; (as @mnx, which is out of reach)
    iny
    bcc @mr
    jmp @mend+UTIL_A
@mhit:
    sta tmp5                ; 4-bit chunk mask (1..15)
    lda #0
    sta rchunk,y
    lda draw_tl             ; tile columns drawn on, for the next copy onto it
    cmp ROW_MIN,y
    bcs @mmx
    sta ROW_MIN,y
@mmx:
    lda draw_tr
    cmp ROW_MAX,y
    bcc @mex
    sta ROW_MAX,y
@mex:
    tya
    lsr a                   ; C = y & 1, A = byte offset (0..5)
    tax
    lda tmp5
    bcc @mpack
    asl a
    asl a
    asl a
    asl a
    sta tmp5
@mpack:
    txa
    clc
    adc tmp2
    tax
    lda pdirty,x
    ora tmp5
    sta pdirty,x
    ; Drawing onto page 0: mark these chunks in pdirty[q] of every page q (1..3)
    ; that is still a copy of page 0 (pdsrc[q]==0) so their next copy from page
    ; 0 stays incremental (only these chunks) instead of a full 48-chunk copy.
    ; Kept as a tight inline loop (tmp0/tmp1 are dead throughout this function):
    ; an out-of-line helper would have to live in the FIXED bank, which is full.
    lda sh6
    bne @mnoq
    txa                     ; X = row byte offset (tmp2==0 since sh6==0)
    clc
    adc #6
    sta tmp0                ; tmp0 = pdirty index for q=1
    lda #1
    sta tmp1                ; tmp1 = q
@mcq:
    lda tmp1
    tax
    lda pdsrc,x             ; pdsrc[q]
    bne @mcn
    lda #$0E                ; (its extents aren't mapped: whole chunks then)
    sta ext_bad
    lda tmp0
    tax
    lda pdirty,x
    ora tmp5
    sta pdirty,x
@mcn:
    inc tmp1
    lda tmp0
    clc
    adc #6
    sta tmp0
    lda tmp1
    cmp #4
    bcc @mcq
@mnoq:
    tya
    lsr a
    tax
    lda tmp4
    and #1
    beq @mh0s
    lda hchg,x
    ora tmp5
    sta hchg,x
@mh0s:
    lda tmp4
    and #2
    beq @mnx
    lda hchg+6,x
    ora tmp5
    sta hchg+6,x
@mnx:
    cpy tmp3
    iny
    bcs @mend
    jmp @mr+UTIL_A          ; (this runs at $A000, see draw_at)
@mend:
    lda #$FF
    sta dmin
    lda #0
    sta dmax
@none:
    rts

; ---- edge maths of the polygon rasteriser: position-independent, core.s calls
; it at UTIL_A ($A000)
; Return C=1 if slice stays in [0, SCR_W-1] with xl <= xr for all rcnt rows.
check_onscr:
    lda xl+2
    ora xr+2
    bne @no
    lda xl+1
    cmp #SCR_W
    bcs @no
    lda xr+1
    cmp #SCR_W
    bcs @no
    lda xr
    cmp xl
    lda xr+1
    sbc xl+1
    bcc @no
    ldx rcnt
    dex
    stx m2
    ldx #0                  ; xl + (rcnt-1)*sl -> tmp0..tmp1
    jsr edge_bot+UTIL_A
    bcc @no
    ldx #3                  ; xr + (rcnt-1)*sr -> tmp3..tmp4
    jsr edge_bot+UTIL_A
    bcc @no
    lda tmp3                ; require xl_bot <= xr_bot
    cmp tmp0
    lda tmp4
    sbc tmp1
    bcc @no
    sec
    rts
@no:
    clc
    rts

; X=0 (xl/sl -> tmp0..1) or X=3 (xr/sr -> tmp3..4); C=1 if in [0, SCR_W-1].
edge_bot:
    lda sl+2,x
    bmi @neg
    bne @bad
    lda sl,x
    sta m1
    lda sl+1,x
    sta m1+1
    jsr mul24_8+UTIL_A
    clc
    lda xl,x
    adc prod
    sta tmp0,x
    lda xl+1,x
    adc prod+1
    sta tmp1,x
    lda xl+2,x
    adc prod+2
    bne @bad
    beq @chk
@neg:
    cmp #$FF
    bne @bad
    lda sl,x
    ora sl+1,x
    beq @bad
    sec
    lda #0
    sbc sl,x
    sta m1
    lda #0
    sbc sl+1,x
    sta m1+1
    jsr mul24_8+UTIL_A
    sec
    lda xl,x
    sbc prod
    sta tmp0,x
    lda xl+1,x
    sbc prod+1
    sta tmp1,x
    lda xl+2,x
    sbc prod+2
    bne @bad
@chk:
    lda tmp1,x
    cmp #SCR_W
    bcs @bad
    sec
    rts
@bad:
    clc
    rts

; unsigned 16-bit (m1+1:m1) x 8-bit (m2) -> prod[0..2] via MMC5 multiplier
mul24_8:
    lda m1
    sta $5205
    lda m2
    sta $5206
    lda $5205
    sta prod
    lda $5206
    sta prod+1
    lda m1+1
    sta $5205
    lda $5205
    clc
    adc prod+1
    sta prod+1
    lda $5206
    adc #0
    sta prod+2
    rts

; signed dx (tmp0/1) over hh rows -> step tmp2..tmp4 (16.8 fixed point)
edge_step:
    lda tmp0
    ora tmp1
    bne @es_nz
    sta tmp2                ; vertical edge (dx == 0): step = 0
    sta tmp3
    sta tmp4
    rts
@es_nz:
    lda tmp1
    sta sign
    bpl @pos
    sec
    lda #0
    sbc tmp0
    sta tmp0
    lda #0
    sbc tmp1
    sta tmp1
@pos:
    lda hh+1
    beq @small
    ; very tall edge: halve both until it fits a byte
    lda hh
    sta tmp5
    lda hh+1
    sta tmp6
@shr:
    lsr tmp6
    ror tmp5
    lsr tmp1
    ror tmp0
    lda tmp6
    bne @shr
    lda tmp5
    bne @div
    lda #1
@div:
    tax
    bne @tab                ; h >= 1 here
@small:
    ldx hh
    cpx #1
    bne @tab
    lda #0                  ; one row: step = dx << 8
    sta tmp2
    lda tmp0
    sta tmp3
    lda tmp1
    sta tmp4
    clv
    bvc @sign
@tab:
    lda tmp0
    sta m1
    lda tmp1
    sta m1+1
    lda rcp_lo+UTIL_A,x
    sta m2
    lda rcp_hi+UTIL_A,x
    sta m2+1
    jsr umul16              ; dx * (65536 / h) >> 8
    lda prod+1
    sta tmp2
    lda prod+2
    sta tmp3
    lda prod+3
    sta tmp4
@sign:
    lda sign
    bpl @r
    sec
    lda #0
    sbc tmp2
    sta tmp2
    lda #0
    sbc tmp3
    sta tmp3
    lda #0
    sbc tmp4
    sta tmp4
@r:
    rts


; Scroll the page mapped at $6000 (sh6) vertically in-place by signed NES lines
; tmp5 (non-zero, -95..95). Uses an 8x-unrolled 40-byte scanline copier.
util_scroll_inplace:
    lda sh6
    jsr touch_all
    jsr invalidate
    ldx sh6
    lda #$FF
    sta pdsrc,x
    lda tmp5
    bmi @up
    ldx #SCR_H-1
@dn_l:
    txa
    sec
    sbc tmp5
    bcc @tpal
    tay
    jsr @copy_line
    dex
    bpl @dn_l
    bmi @tpal
@up:
    ldx #0
@up_l:
    txa
    sec
    sbc tmp5
    cmp #SCR_H
    bcs @tpal
    tay
    jsr @copy_line
    inx
    cpx #SCR_H
    bne @up_l
@tpal:
    lda tmp5
    clc
    adc #4
    cmp #$80
    ror a
    cmp #$80
    ror a
    cmp #$80
    ror a
    beq @done               ; dr == 0: small shake (±1..±3 NES px) leaves TILEPAL unchanged
    sta tmp4
    bmi @tp_up
    ldx #11
@tp_dn:
    txa
    sec
    sbc tmp4
    bcc @done
    tay
    jsr @copy_trow
    dex
    bpl @tp_dn
    rts
@tp_up:
    ldx #0
@tp_ul:
    txa
    sec
    sbc tmp4
    cmp #12
    bcs @done
    tay
    jsr @copy_trow
    inx
    cpx #12
    bne @tp_ul
@done:
    rts
@copy_line:
    lda row_lo,y
    sta s0
    lda row_hi,y
    sta s0+1
    lda row_lo,x
    sta p0
    lda row_hi,x
    sta p0+1
    ldy #39
@cl:
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    lda (s0),y
    sta (p0),y
    dey
    bpl @cl
    rts
@copy_trow:
    lda tile_row20,y
    sta s0
    lda tile_row20,x
    sta p0
    lda #>TILEPAL
    sta s0+1
    sta p0+1
    ldy #19
@ctl:
    lda (s0),y
    sta (p0),y
    dey
    bpl @ctl
    rts


; 3x4 glyphs for ASCII 32-95, top three bits of each row (original design)
font:
    .include "gen/font.inc"
    .include "gen/skip.inc"

; rasteriser tables, read at $A000 (+UTIL_A) while drawing
    .include "gen/rtables.inc"
