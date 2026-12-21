; awnes runtime, fixed bank ($E000): reset, NMI/IRQ, the VM and the rasteriser.
; Original code for the Another World VM format; ships with no game data.

.segment "CODE"

; ================================================================ reset
reset:
    sei
    cld
    ldx #$FF
    txs
    lda #0
    sta PPUCTRL
    sta PPUMASK
    sta $4010
    lda #$40
    sta $4017
    bit PPUSTATUS
@vb1:
    bit PPUSTATUS
    bpl @vb1
    ; MMC5: 8 KB PRG banks, 8 KB CHR (RAM), PRG-RAM writable
    lda #3
    sta MMC5_PRGMODE
    lda #0
    sta MMC5_CHRMODE
    sta MMC5_CHR7
    sta MMC5_EXMODE
    sta MMC5_NTMAP          ; every nametable is CIRAM page 0
    lda #2
    sta MMC5_RAMP1
    lda #1
    sta MMC5_RAMP2
    lda #0
    sta MMC5_IRQST
    ; clear zero page and RAM
    lda #0
    tax
@clr:
    sta $00,x
    sta $0200,x
    sta $0300,x
    sta $0400,x
    sta $0500,x
    sta $0600,x
    sta $0700,x
    inx
    bne @clr
@vb2:
    bit PPUSTATUS
    bpl @vb2
    lda #ROM|UTIL_BANK
    sta sh8
    sta MMC5_BANK8
    jsr util_init           ; CHR, nametable, palette, VM state, first part
    jsr map_code_banks
    lda #0
    sta sh6
    sta MMC5_BANK6
    ; turn on NMI; rendering starts in the first NMI
    bit PPUSTATUS
@vb3:
    bit PPUSTATUS
    bpl @vb3
    lda #$80
    sta PPUCTRL
    cli
main_loop:
    jsr vm_frame
    jmp main_loop

; ================================================================ NMI
nmi:
    pha
    txa
    pha
    tya
    pha
    lda flip_pend
    beq @noflip
    lda shown_pt
    eor #1
    sta shown_pt
    lda #0
    sta flip_pend
    lda #1
    sta ex_pend
    lda spr_next            ; the frame's subtitle comes in with it
    sta spr_on
    lda oam_next
    cmp oam_cur
    beq @f0
    sta oam_cur
    lda #1
    sta pal_dirty           ; and its colour
@f0:
    inc frames
    bne @f1
    inc frames+1
@f1:
    lda pal_pend
    beq @noflip
    ldx #15
@cp:
    lda pal_next,x
    sta pal_cur,x
    dex
    bpl @cp
    lda #0
    sta pal_pend
    lda #1
    sta pal_dirty
@noflip:
    lda skip_vis            ; the countdown has its own OAM page (no subtitle then)
    beq @subspr
    lda #0
    sta MMC5_BANK6
    lda #SKIP_OAM
    bne @dma
@subspr:
    lda spr_on              ; OAM every frame while a subtitle shows
    beq @nodma
    lda #0
    sta MMC5_BANK6
    lda oam_cur
@dma:
    sta $4014
    lda sh6
    sta MMC5_BANK6
@nodma:
    lda pal_dirty
    beq @nopal
@wpal:
    ; All four background palettes: each 8x8 window tile picks one through
    ; ExRAM (MMC5 extended attributes). Colour 0 of every palette is the
    ; backdrop, black all frame ($3F00 stays $0F), so the border and the
    ; rows below the window stay black while rendering is off for uploads.
    ; Written in vblank only: $2006/$2007 sequences race the fetcher otherwise.
    bit PPUSTATUS
    lda #$3F
    sta PPUADDR
    lda #$00
    sta PPUADDR
    lda #$0F
    sta PPUDATA
    ldx #1
@wp:
    lda pal_cur,x
    sta PPUDATA
    inx
    cpx #16
    bne @wp
    lda #$0F                ; sprite palette 0: subtitle text, black shadow
    sta PPUDATA
    lda sub_col
    sta PPUDATA
    lda #$0F
    sta PPUDATA
    lda #0
    sta pal_dirty
@nopal:
    bit PPUSTATUS
    lda #0
    sta PPUADDR
    sta PPUADDR
    sta PPUSCROLL
    sta PPUSCROLL
    lda shown_pt
    asl a
    asl a
    asl a
    asl a
    ora #$88                ; NMI on, sprites from the $1000 pattern table
    ldx skip_vis
    beq @ctl
    and #$F7                ; the countdown's: from the $0000 table
@ctl:
    sta PPUCTRL
    lda spr_on
    ora skip_vis
    beq @m0
    lda #$1A                ; background and sprites on
    bne @m1
@m0:
    lda #$0A                ; background on
@m1:
    sta PPUMASK
    lda #IRQ_LINE
    sta MMC5_IRQLINE
    lda #$80
    sta MMC5_IRQST
    ; the flip itself: the window's ExRAM bytes take the new page's tile
    ; palettes and CHR bank. Done after the PPU set-up, while the border rows
    ; at the top are drawn (ExRAM in mode 2 meanwhile; the window starts at
    ; line 64, long after this ends).
    lda ex_pend
    beq @noex
    lda #0
    sta ex_pend
    lda shA
    pha
    lda sh6
    pha
    lda up_page
    sta MMC5_BANK6
    lda #ROM|UPLOAD_BANK+3
    sta MMC5_BANKA
    jsr $A000
    pla
    sta MMC5_BANK6
    pla
    sta MMC5_BANKA
@noex:
    lda snd_on              ; music & SFX: one frame of the player (util bank)
    ora sfx_p_dur
    ora sfx_t_dur
    ora sfx_n_dur
    ora sfx_seq_dur
    beq @nosnd
    lda shA
    pha
    lda #ROM|UTIL_BANK
    sta MMC5_BANK8
    jsr util_snd_frame
    lda sh8
    sta MMC5_BANK8
    pla
    sta MMC5_BANKA
@nosnd:
    ; DMC-safe joypad double-read (repeat until two consecutive reads match)
    ldy #4
    lda #1
    sta JOY1
    lda #0
    sta JOY1
    ldx #8
@joy1:
    lda JOY1
    lsr a
    rol joy_prev
    dex
    bne @joy1
@joy_loop:
    lda #1
    sta JOY1
    lda #0
    sta JOY1
    ldx #8
@joy2:
    lda JOY1
    lsr a
    rol joy_tmp
    dex
    bne @joy2
    lda joy_tmp
    cmp joy_prev
    beq @joy_ok
    sta joy_prev
    dey
    bne @joy_loop
@joy_ok:
    sta joy
    ; hold Start to skip: count the frames Start is held in any skippable part
    ; (letting go starts again), show the seconds left, and at SKIP_FRAMES ask
    ; vm_frame to switch part. Shown from the next NMI.
    ldx cur_part
    cpx #16
    bcs @nohold
    lda skip_map,x
    bmi @nohold
    lda joy
    and #JOY_START
    beq @nohold
    lda skip_t
    cmp #SKIP_FRAMES
    bcs @hidecd             ; asked already: wait for the part to change
    inc skip_t
    lda skip_t
    cmp #SKIP_FRAMES
    bcc @count
    sta skip_go
    bcs @hidecd
@nohold:
    lda #0
    sta skip_t
@hidecd:
    lda #0
    sta skip_vis
    beq @cdone
@count:
    ldx #SKIP_DIGIT         ; 3, then 2, then 1 (a second is 60 frames)
    cmp #60
    bcc @dig
    inx
    cmp #120
    bcc @dig
    inx
@dig:
    lda #0
    sta MMC5_BANK6
    stx SKIP_OAM*256+SKIP_DSPR*4+3     ; the digit's tile (OAM byte 3)
    lda sh6
    sta MMC5_BANK6
    lda #1
    sta skip_vis
@cdone:
    inc nmi_count
    pla
    tay
    pla
    tax
    pla
    rti

; ================================================================ IRQ
; Line IRQ_LINE: the window is done. Turn rendering off and copy a quarter of
; the page being shown next into the hidden pattern table.
irq:
    pha
    txa
    pha
    tya
    pha
    lda MMC5_IRQST          ; acknowledge
    ; No palette write here: the backdrop (palette 0, colour 0) has been
    ; black since reset, so the dots below the window show black as soon as
    ; rendering goes off — no grey strip on the IRQ line. (Writing $3F00
    ; mid-scanline would race the fetcher's use of v and could miss.)
    lda #0
    sta PPUMASK
    lda up_state
    bne @up
    jmp @done
@up:
    lda shA
    pha
    lda sh6
    pha
    lda up_page
    sta MMC5_BANK6
    lda #UP_ROWS            ; rows that fit before the NMI (3 for the centred window)
    sta up_state
@row:
    lda up_rows
    ora up_rows+1
    beq @fin
    ldx up_next             ; lowest row still to send (rows go in order)
@find:
    lda up_rows
    and rowbit_lo,x
    bne @got
    lda up_rows+1
    and rowbit_hi,x
    bne @got
    inx
    bne @find
@got:
    txa
    clc
    adc #1
    sta up_next
    lda up_rows             ; clear it
    eor rowbit_lo,x
    sta up_rows
    lda up_rows+1
    eor rowbit_hi,x
    sta up_rows+1
    lda row_ubank,x
    sta MMC5_BANKA
    lda row_uentry,x
    sta cjmp_irq+1
    lda #0
    sta cjmp_irq
    lda shown_pt
    eor #1
    asl a
    asl a
    asl a
    asl a
    ora row_ppuhi,x
    bit PPUSTATUS
    sta PPUADDR
    lda row_ppulo,x
    sta PPUADDR
    jsr @go
    dec up_state
    bne @row
    lda up_rows             ; budget used up: more next frame, unless done
    ora up_rows+1
    bne @more
@fin:
    lda sub_pend            ; subtitle tiles go with the last pass
    beq @flip
    lda up_state            ; no time left in this one: next frame
    beq @more
    lda #0
    sta sub_pend
    sta MMC5_BANK6          ; page 0's bank holds them
    bit PPUSTATUS
    lda #>($1000+SUB_TILE*16)
    sta PPUADDR
    lda #<($1000+SUB_TILE*16)
    sta PPUADDR
    ldx #0
@st:
    lda SUB_TILES,x
    sta PPUDATA
    inx
    bpl @st
@flip:
    lda #0
    sta up_state
    lda #1
    sta flip_pend
    bne @rest
@more:
    lda #1
    sta up_state
@rest:
    pla
    sta MMC5_BANK6
    pla
    sta MMC5_BANKA
@done:
    pla
    tay
    pla
    tax
    pla
    rti
@go:
    jmp (cjmp_irq)

; per tile row: upload bank, entry page, and its offset in a pattern table
row_ubank:  .byte ROM|UPLOAD_BANK, ROM|UPLOAD_BANK, ROM|UPLOAD_BANK, ROM|UPLOAD_BANK
            .byte ROM|UPLOAD_BANK+1, ROM|UPLOAD_BANK+1, ROM|UPLOAD_BANK+1, ROM|UPLOAD_BANK+1
            .byte ROM|UPLOAD_BANK+2, ROM|UPLOAD_BANK+2, ROM|UPLOAD_BANK+2, ROM|UPLOAD_BANK+2
row_uentry: .byte $A0, $A8, $B0, $B8, $A0, $A8, $B0, $B8, $A0, $A8, $B0, $B8
row_ppulo:  .byte <0, <320, <640, <960, <1280, <1600, <1920, <2240, <2560, <2880, <3200, <3520
row_ppuhi:  .byte >0, >320, >640, >960, >1280, >1600, >1920, >2240, >2560, >2880, >3200, >3520

; A = page, hr = tile rows of it that changed: halves holding that page must
; send those rows again next time
touch_rows:
    cmp hsrc
    bne @h1
    pha
    lda hchg_lo
    ora hr
    sta hchg_lo
    lda hchg_hi
    ora hr+1
    sta hchg_hi
    pla
@h1:
    cmp hsrc+1
    bne @r
    pha
    lda hchg_lo+1
    ora hr
    sta hchg_lo+1
    lda hchg_hi+1
    ora hr+1
    sta hchg_hi+1
    pla
@r:
    rts
touch_all:                  ; A = page, every row changed
    pha
    lda #$FF
    sta hr
    lda #$0F
    sta hr+1
    pla
    jmp touch_rows

; ================================================================ banks
map_code_banks:             ; code_cur at $8000, code_cur+1 at $A000
    lda code_cur
    ora #ROM
    sta sh8
    sta MMC5_BANK8
    clc
    adc #1
    sta shA
    sta MMC5_BANKA
    rts

map_util:                   ; util code at $8000 (caller restores with map_code_banks)
    lda #ROM|UTIL_BANK
    sta sh8
    sta MMC5_BANK8
    rts

map_dir:
    lda #ROM|DIR_BANK
    sta shA
    sta MMC5_BANKA
    rts

map_pal:
    lda pal_bank
    ora #ROM
    sta shA
    sta MMC5_BANKA
    rts

map_work:
    lda work_page
    sta sh6
    sta MMC5_BANK6
    rts

; calls into the util bank: jsr call_util with the routine in vecjmp
call_util:
    jsr map_util
    jsr @go
    php                     ; keep the routine's carry (util_sub_ok answers in it)
    jsr map_code_banks      ; (which clears it)
    plp
    rts
@go:
    jmp (vecjmp)

; ================================================================ VM frame
vm_frame:
    lda skip_go             ; Start held long enough (NMI): to the skip target
    beq @noskip
    lda #0
    sta skip_go
    ldx cur_part
    cpx #16
    bcs @noskip
    lda skip_map,x
    bmi @noskip
    sta req_part
    lda #<util_skip
    sta vecjmp
    lda #>util_skip
    sta vecjmp+1
    jsr call_util
@noskip:
    lda joy
    and #JOY_SELECT
    beq @nosel
    lda req_part
    cmp #$FF
    bne @nosel
    lda cur_part
    cmp #8
    beq @nosel
    lda #<util_code_screen
    sta vecjmp
    lda #>util_code_screen
    sta vecjmp+1
    jsr call_util
@nosel:
    lda req_part
    cmp #$FF
    beq @nopart
    jsr materialize_all     ; old part's colours and shapes
    lda #<util_load_part
    sta vecjmp
    lda #>util_load_part
    sta vecjmp+1
    jsr call_util
    lda #1
    sta rq_any
@nopart:
    ; apply requests from the last frame (only if a thread made one)
    lda rq_any
    beq @runall
    lda #0
    sta rq_any
    ldx #63
@setup:
    lda th_rst,x
    sta th_st,x
    lda th_rq_hi,x
    cmp #$FF
    bne @req
    lda th_rq_lo,x
    cmp #$FF
    beq @next
@req:
    lda th_rq_lo,x
    sta th_pc_lo,x
    lda th_rq_hi,x
    sta th_pc_hi,x
    cmp #$FF
    bne @keep
    lda th_rq_lo,x
    cmp #$FE
    bne @keep
    lda #$FF                ; kill
    sta th_pc_lo,x
@keep:
    lda #$FF
    sta th_rq_lo,x
    sta th_rq_hi,x
@next:
    dex
    bpl @setup
@runall:
    ; run every active thread
    lda #0
    sta thread
@run:
    ldx thread
    lda th_st,x
    bne @skip
    lda th_pc_hi,x
    cmp #$FF
    bne @go
    lda th_pc_lo,x
    cmp #$FF
    beq @skip
@go:
    jsr run_thread
    lda req_part
    cmp #$FF
    bne @endrun             ; a new part starts at once, like the original
@skip:
    inc thread
    lda thread
    cmp #64
    bne @run
@endrun:
    jsr read_input
    inc vmframes
    bne @vf
    inc vmframes+1
@vf:
    rts

; joypad -> the engine's input variables
; NOTE: the NMI shift-in builds `joy` with the pad bits reversed (it rotates
; the LSB-first pad reads in through bit 0): joy bit0 = Right, 1 = Left,
; 2 = Down, 3 = Up, 6 = B, 7 = A. The masks below match that layout.
read_input:
    lda #0
    sta tmp0                ; mask
    ldx #0                  ; left/right
    ldy #0                  ; up/down
    lda joy
    and #$01                ; right
    beq @nr
    ldx #1
    lda tmp0
    ora #1
    sta tmp0
@nr:
    lda joy
    and #$02                ; left
    beq @nl
    ldx #$FF
    lda tmp0
    ora #2
    sta tmp0
@nl:
    lda joy
    and #$04                ; down
    beq @nd
    ldy #1
    lda tmp0
    ora #4
    sta tmp0
@nd:
    lda joy
    and #$48                ; up, or B as jump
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
    and #$80                ; A = action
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

sext:                       ; A -> $00 or $FF by its sign
    and #$80
    beq @p
    lda #$FF
@p:
    rts

; ================================================================ threads
; set the VM pc to tmp0 (lo) / tmp1 (hi)
set_pc:
    lda tmp1
    lsr a
    lsr a
    lsr a
    lsr a
    lsr a
    clc
    adc code_base
    sta code_cur
    lda tmp1
    and #$1F
    ora #$80
    sta ip+1
    lda tmp0
    sta ip
    jmp map_code_banks

; the VM pc -> tmp0/tmp1
get_pc:
    lda ip
    sta tmp0
    lda code_cur
    sec
    sbc code_base
    asl a
    asl a
    asl a
    asl a
    asl a
    sta tmp1
    lda ip+1
    and #$1F
    ora tmp1
    sta tmp1
    rts

run_thread:
    ldx thread
    lda th_pc_lo,x
    sta tmp0
    lda th_pc_hi,x
    sta tmp1
    jsr set_pc
    lda #0
    sta brk_flag
    sta csp
@loop:
    lda ip+1                ; keep ip below $A000; $A000 holds the next bank
    cmp #$A0
    bcc @ok
    sbc #$20
    sta ip+1
    inc code_cur
    jsr map_code_banks
@ok:
    jsr fetchb
    sta opcode
    tax                     ; flags from the opcode (fetchb leaves inc's)
    bmi @cine
    cmp #$40
    bcs @sprite
    cmp #$1B
    bcs @bad
    asl a
    tax
    lda optab,x
    sta vecjmp
    lda optab+1,x
    sta vecjmp+1
    jsr @dispatch
    lda brk_flag
    beq @loop
    jmp @save
@cine:
    jsr op_draw_cine
    jmp @loop
@sprite:
    jsr op_draw_sprite
    jmp @loop
@bad:
    lda #2                  ; unknown opcode: stop this thread
    sta brk_flag
@save:
    ldx thread
    lda brk_flag
    cmp #2
    beq @kill
    jsr get_pc
    ldx thread
    lda tmp0
    sta th_pc_lo,x
    lda tmp1
    sta th_pc_hi,x
    rts
@kill:
    lda #$FF
    sta th_pc_lo,x
    sta th_pc_hi,x
    rts
@dispatch:
    jmp (vecjmp)

fetchb:                     ; next bytecode byte -> A
    ldy #0
    lda (ip),y
    inc ip
    bne @r
    inc ip+1
@r:
    rts

fetchw:                     ; next big-endian word -> tmp1 (hi) / tmp0 (lo)
    ldy #0
    lda (ip),y
    sta tmp1
    iny
    lda (ip),y
    sta tmp0
    lda ip
    clc
    adc #2
    sta ip
    bcc @r
    inc ip+1
@r:
    rts

optab:
    .word op_movconst, op_mov, op_add, op_addconst, op_call, op_ret, op_yield, op_jmp
    .word op_install, op_jnz, op_condjmp, op_setpal, op_tasks, op_selpage, op_fillpage, op_copypage
    .word op_display, op_kill, op_string, op_sub, op_and, op_or, op_shl, op_shr
    .word op_sound, op_resource, op_music

op_movconst:
    jsr fetchb
    tax
    jsr fetchw
    lda tmp0
    sta var_lo,x
    lda tmp1
    sta var_hi,x
    rts

op_mov:
    jsr fetchb
    tax
    jsr fetchb
    tay
    lda var_lo,y
    sta var_lo,x
    lda var_hi,y
    sta var_hi,x
    rts

op_add:
    jsr fetchb
    tax
    jsr fetchb
    tay
    clc
    lda var_lo,x
    adc var_lo,y
    sta var_lo,x
    lda var_hi,x
    adc var_hi,y
    sta var_hi,x
    rts

op_sub:
    jsr fetchb
    tax
    jsr fetchb
    tay
    sec
    lda var_lo,x
    sbc var_lo,y
    sta var_lo,x
    lda var_hi,x
    sbc var_hi,y
    sta var_hi,x
    rts

op_addconst:
    jsr fetchb
    tax
    jsr fetchw
    clc
    lda var_lo,x
    adc tmp0
    sta var_lo,x
    lda var_hi,x
    adc tmp1
    sta var_hi,x
    rts

op_and:
    jsr fetchb
    tax
    jsr fetchw
    lda var_lo,x
    and tmp0
    sta var_lo,x
    lda var_hi,x
    and tmp1
    sta var_hi,x
    rts

op_or:
    jsr fetchb
    tax
    jsr fetchw
    lda var_lo,x
    ora tmp0
    sta var_lo,x
    lda var_hi,x
    ora tmp1
    sta var_hi,x
    rts

op_shl:
    jsr fetchb
    tax
    jsr fetchw
    lda tmp1
    bne @zero
    ldy tmp0
    cpy #16
    bcs @zero
    cpy #0
    beq @r
@l:
    asl var_lo,x
    rol var_hi,x
    dey
    bne @l
@r:
    rts
@zero:
    lda #0
    sta var_lo,x
    sta var_hi,x
    rts

op_shr:                     ; logical shift, as the original treats it as unsigned
    jsr fetchb
    tax
    jsr fetchw
    lda tmp1
    bne @zero
    ldy tmp0
    cpy #16
    bcs @zero
    cpy #0
    beq @r
@l:
    lsr var_hi,x
    ror var_lo,x
    dey
    bne @l
@r:
    rts
@zero:
    lda #0
    sta var_lo,x
    sta var_hi,x
    rts

op_call:
    jsr fetchw
    lda tmp0
    pha
    lda tmp1
    pha
    jsr get_pc
    ldx csp
    cpx #64
    bcs @over
    lda tmp0
    sta cs_lo,x
    lda tmp1
    sta cs_hi,x
    inc csp
    pla
    sta tmp1
    pla
    sta tmp0
    jmp set_pc
@over:
    pla
    pla
    lda #2
    sta brk_flag
    rts

op_ret:
    ldx csp
    beq @under
    dex
    stx csp
    lda cs_lo,x
    sta tmp0
    lda cs_hi,x
    sta tmp1
    jmp set_pc
@under:
    lda #2
    sta brk_flag
    rts

op_yield:
    lda #1
    sta brk_flag
    rts

op_kill:
    lda #2
    sta brk_flag
    rts

op_jmp:
    jsr fetchw
    jmp set_pc

op_install:
    jsr fetchb
    and #63
    tax
    jsr fetchw
    lda tmp0
    sta th_rq_lo,x
    lda tmp1
    sta th_rq_hi,x
    lda #1
    sta rq_any
    rts

op_jnz:                     ; --var; jump if not zero
    jsr fetchb
    tax
    lda var_lo,x
    bne @d
    dec var_hi,x
@d:
    dec var_lo,x
    lda var_lo,x
    ora var_hi,x
    bne op_jmp
    jmp skip2

skip2:
    lda ip
    clc
    adc #2
    sta ip
    bcc @r
    inc ip+1
@r:
    rts

op_condjmp:
    jsr fetchb
    sta tmp4                ; condition
    jsr fetchb
    tax
    lda var_lo,x
    sta tmp2                ; b
    lda var_hi,x
    sta tmp3
    lda tmp4
    bmi @var
    and #$40
    bne @imm16
    jsr fetchb              ; a = unsigned byte
    sta tmp0
    lda #0
    sta tmp1
    jmp @cmp
@var:
    jsr fetchb
    tax
    lda var_lo,x
    sta tmp0
    lda var_hi,x
    sta tmp1
    jmp @cmp
@imm16:
    jsr fetchw
@cmp:
    ; signed compare b (tmp2/3) with a (tmp0/1) -> tmp5: 1 equal, 2 b<a, 4 b>a
    lda tmp2
    cmp tmp0
    bne @ne
    lda tmp3
    cmp tmp1
    bne @ne
    lda #1
    bne @have
@ne:
    lda tmp2
    cmp tmp0
    lda tmp3
    sbc tmp1
    bvc @nov
    eor #$80
@nov:
    bmi @less
    lda #4
    bne @have
@less:
    lda #2
@have:
    sta tmp5
    lda tmp4
    and #7
    tax
    lda tmp5
    and cond_mask,x
    beq @no
    jmp op_jmp
@no:
    jmp skip2
; per condition: which results (bit0 equal, bit1 less, bit2 greater) jump
cond_mask: .byte 1, 6, 4, 5, 2, 3, 0, 0

op_setpal:
    jsr fetchw
    lda tmp1
    sta pal_req
    and #31                 ; its colour plan: drawing from now on uses it
    tay
    jsr map_pal
    lda pal_lo
    sta ptr0
    lda pal_hi
    sta ptr0+1
    lda (ptr0),y
    sta cur_plan
    rts

; A = colour plan: lut/lut2/lnext hold it (loaded from the directory if not)
ensure_plan:
    cmp lut_plan
    beq @r
    sta tmp2
    lda #<util_load_plan
    sta vecjmp
    lda #>util_load_plan
    sta vecjmp+1
    jmp call_util
@r:
    rts

op_tasks:
    jsr fetchb
    sta tmp2
    jsr fetchb
    and #63
    sta tmp3
    jsr fetchb
    sta tmp4
    lda tmp3
    cmp tmp2
    bcc @r
    lda #1
    sta rq_any
    ldx tmp2
@l:
    lda tmp4
    cmp #2
    beq @kill
    bcs @n
    sta th_rst,x
    jmp @n
@kill:
    lda #$FE
    sta th_rq_lo,x
    lda #$FF
    sta th_rq_hi,x
@n:
    cpx tmp3
    beq @r
    inx
    jmp @l
@r:
    rts

; page number -> real page 0..3 in A
resolve_page:
    cmp #4
    bcc @r
    cmp #$FE
    bne @ff
    lda front
    rts
@ff:
    cmp #$FF
    bne @z
    lda back
    rts
@z:
    lda #0
@r:
    rts

op_selpage:
    jsr fetchb
    jsr resolve_page
    sta work_page
    jmp map_work

op_fillpage:
    jsr fetchb
    jsr resolve_page
    sta tmp6
    lda cur_plan
    jsr ensure_plan
    jsr fetchb
    ldx tmp6
    bne @lazy
    pha
    jsr page0_write         ; page 0 is never deferred (this may draw pages
    pla                     ; that wait on it, so the colour comes after)
    jsr color_planes
    lda #$FF
    sta psub_hi
    lda #0
    jmp fill_page
@lazy:
    sta pfa,x               ; the VM colour: its planes come when it is drawn
    lda #$FF
    sta psub_hi,x
    lda #1
    sta pkind,x
    lda #0                  ; whatever was waiting to be drawn there is gone
    sta pend_lo,x
    sta pend_hi,x
    rts

op_copypage:
    jsr fetchb
    sta tmp6
    jsr fetchb
    jsr resolve_page
    sta tmp7                ; destination
    lda tmp6
    cmp #$FE
    bcs @plain
    and #$BF
    sta tmp6
    and #$80
    beq @plain
    lda tmp6
    and #3
    sta tmp6
    ; scrolled copy: done now, onto both pages as they stand
    jsr save67
    lda tmp6
    jsr materialize
    jsr load67
    lda tmp7
    jsr materialize
    jsr load67
    lda tmp7
    jsr before_write
    jsr load67
    pla
    pla
    jsr copy_sub
    jmp copy_page_scroll
@plain:
    lda tmp6
    jsr resolve_page
    sta tmp6
    cmp tmp7
    beq @r
    jsr save67
    lda tmp6
    jsr materialize         ; the source as it stands now
    jsr load67
    ldx tmp7
    bne @lazy
    jsr page0_write
    jsr load67
    pla
    pla
    jsr copy_sub
    jmp copy_page
@lazy:
    pla
    pla
    jsr copy_sub
    ldx tmp7
    lda #2
    sta pkind,x
    lda tmp6
    sta pfa,x
    lda #0
    sta pend_lo,x
    sta pend_hi,x
@r:
    rts

; the subtitle of page tmp6 goes with its copy onto page tmp7
copy_sub:
    ldx tmp6
    ldy tmp7
    lda psub_lo,x
    sta psub_lo,y
    lda psub_hi,x
    sta psub_hi,y
    lda psub_x,x
    sta psub_x,y
    lda psub_y,x
    sta psub_y,y
    lda psub_c,x
    sta psub_c,y
    rts

; tmp6/tmp7 on the stack (under the return address) and back
save67:
    pla
    sta cjmp
    pla
    sta cjmp+1
    lda tmp6
    pha
    lda tmp7
    pha
    lda cjmp+1
    pha
    lda cjmp
    pha
    rts
load67:                     ; read them back, leave them on the stack
    tsx
    lda $0103,x
    sta tmp7
    lda $0104,x
    sta tmp6
    rts

op_display:
    jsr fetchb
    cmp #$FE
    beq @show
    cmp #$FF
    bne @set
    lda front
    ldx back
    stx front
    sta back
    jmp @show
@set:
    jsr resolve_page
    sta front
@show:
    lda #0
    sta var_lo+VAR_COUNTER
    sta var_hi+VAR_COUNTER
    ; Real-time pacing: VM ticks keep to VAR_PAUSE x 20 ms on the clock
    ; (5 quarter frames per slice). A tick that runs late isn't shown: its
    ; page is never drawn, so the next ticks catch up. Every MAX_DROPS
    ; dropped frames one is shown regardless. VAR_PAUSE 0 means "as fast as
    ; drawing goes", so every frame is shown, as before.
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
    adc tmp0                ; x5, up to 400: carry is bit 8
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
    lda deadline            ; wait while the tick is early
    sec
    sbc nmi_count
    beq @due
    bpl @early
    cmp #$C4                ; over 60 frames behind (a load, say): start afresh
    bcs @due
    lda nmi_count
    sta deadline
@due:
    lda pace_off
    bne @shownow
    lda drops
    cmp #MAX_DROPS
    bcs @shownow
    lda up_state            ; still sending the last frame: drop this one
    ora flip_pend
    bne @drop
    lda deadline            ; behind the clock: drop this one
    cmp nmi_count
    bne @drop
    beq @shownow
@drop:
    inc drops
    rts
@shownow:
    lda #0
    sta drops
    lda front               ; drawing it while the last frame is still being
    cmp up_page             ; sent is fine, unless it is that same page
    bne @draw
@same:
    lda up_state
    ora flip_pend
    bne @same
@draw:
    lda front
    jsr materialize         ; draw what is waiting on the page shown
@idle:
    lda up_state            ; wait for the last frame to finish sending
    ora flip_pend
    bne @idle
    ; new palette: shown with this page
    lda pal_req
    cmp #$FF
    beq @nopal
    jsr load_palette
@nopal:
    jsr show_sub
    jsr set_tile_banks
    ; only the rows that changed since this page was last sent to the hidden
    ; pattern table half (all of them if it last held another page)
    lda shown_pt
    eor #1
    tax
    lda hsrc,x
    cmp front
    beq @same2
    lda #$FF
    sta up_rows
    lda #$0F
    sta up_rows+1
    bne @rows
@same2:
    lda hchg_lo,x
    sta up_rows
    lda hchg_hi,x
    sta up_rows+1
@rows:
    lda front
    sta hsrc,x
    lda #0
    sta hchg_lo,x
    sta hchg_hi,x
    sta up_next
    lda front
    sta up_page
    lda #1
    sta up_state
    rts

; the front page's subtitle: if it isn't the one in OAM, build it for the flip
show_sub:
    ldx front
    lda psub_lo,x
    cmp cur_sub
    bne @new
    lda psub_hi,x
    cmp cur_sub+1
    bne @new
    cmp #$FF
    beq @same
    lda psub_x,x
    cmp cur_sub+2
    bne @new
    lda psub_y,x
    cmp cur_sub+3
    bne @new
    lda psub_c,x
    cmp cur_sub+4
    beq @same
@new:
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
    bne @build
    lda #0                  ; no subtitle: sprites off at the flip
    sta spr_next
    rts
@build:
    lda #<util_build_sub
    sta vecjmp
    lda #>util_build_sub
    sta vecjmp+1
    jsr call_util
    jsr map_work
    lda #1
    sta sub_pend
    sta spr_next
@same:
    rts

; the front page's tile palette map gets the 4 KB CHR bank the upload writes
; to (the hidden pattern table), so chunk 4 can copy it to ExRAM as it is
set_tile_banks:
    lda front
    sta sh6
    sta MMC5_BANK6
    lda shown_pt
    eor #1
    sta tmp0
    ldx #59                 ; four quarters of the map at once
@l:
    lda TILEPAL,x
    and #$C0
    ora tmp0
    sta TILEPAL,x
    lda TILEPAL+60,x
    and #$C0
    ora tmp0
    sta TILEPAL+60,x
    lda TILEPAL+120,x
    and #$C0
    ora tmp0
    sta TILEPAL+120,x
    lda TILEPAL+180,x
    and #$C0
    ora tmp0
    sta TILEPAL+180,x
    dex
    bpl @l
    jmp map_work

; ================================================================ deferred pages
; Draws onto pages 1-3 are kept as 10-byte records at $7000 in the page's own
; bank and only drawn when the page is shown or copied from. A fill or a copy
; onto such a page drops whatever was waiting there, so a frame that is never
; shown costs no drawing at all. Page 0 (backdrops, and the source of
; copy-from-page-0 fills) is always drawn at once; before it changes, every
; page with records waiting is drawn, since those may read it.
;   record: +0 segment bank (0 = text), shape: +1/+2 offset, +3/+4 x,
;   +5/+6 y, +7/+8 zoom;  text: +1/+2 string id, +3 x, +4 y, +5 colour

; A = segment bank, tmp0/tmp1 = offset, ptx/pty/zoom set
draw_shape_lazy:
    sta stage
    lda tmp0
    sta stage+1
    lda tmp1
    sta stage+2
    lda ptx
    sta stage+3
    lda ptx+1
    sta stage+4
    lda pty
    sta stage+5
    lda pty+1
    sta stage+6
    lda zoom
    sta stage+7
    lda zoom+1
    sta stage+8
; stage holds a record: keep it for later, or draw it now onto page 0
draw_lazy:
    ldx work_page
    beq @now
    lda pend_hi,x           ; records full: draw them first
    cmp #$0F
    bcc @add
    txa
    jsr materialize
    ldx work_page
@add:
    stx sh6
    stx MMC5_BANK6
    lda pend_lo,x
    sta ptr0
    clc
    adc #10
    sta pend_lo,x
    lda pend_hi,x
    tay
    adc #0
    sta pend_hi,x
    tya
    clc
    adc #$70
    sta ptr0+1
    ldy #9
@cp:
    lda stage,y
    sta (ptr0),y
    dey
    bpl @cp
    rts
@now:
    jsr page0_write
    jsr map_work
    ldx #9
@cn:
    lda stage,x
    sta xrec,x
    dex
    bpl @cn
    jsr get_pc
    lda tmp0
    pha
    lda tmp1
    pha
    jsr exec_xrec
    pla
    sta tmp1
    pla
    sta tmp0
    jmp set_pc

; draw the record in xrec onto the page at $6000
exec_xrec:
    lda cur_plan            ; drawn in the colours of the palette asked for last
    jsr ensure_plan         ; (the one the page is about to be shown in)
    lda xrec
    beq @text
    lda xrec+1
    sta tmp0
    lda xrec+2
    sta tmp1
    lda xrec+3
    sta ptx
    lda xrec+4
    sta ptx+1
    lda xrec+5
    sta pty
    lda xrec+6
    sta pty+1
    lda xrec+7
    sta zoom
    lda xrec+8
    sta zoom+1
    lda xrec
    jmp draw_at
@text:
    lda xrec+1
    sta m1
    lda xrec+2
    sta m1+1
    lda xrec+3
    sta txt_x
    lda xrec+4
    sta txt_y
    lda xrec+5
    sta color
    ldx sh6                 ; a page shows one short text as sprites
    lda psub_hi,x
    cmp #$FF
    bne @pix
    lda #<util_sub_ok
    sta vecjmp
    lda #>util_sub_ok
    sta vecjmp+1
    jsr call_util
    bcs @pix
    ldx sh6
    lda m1
    sta psub_lo,x
    lda m1+1
    sta psub_hi,x
    lda txt_x
    sta psub_x,x
    lda txt_y
    sta psub_y,x
    lda color
    sta psub_c,x
    rts
@pix:
    lda #<util_draw_string
    sta vecjmp
    lda #>util_draw_string
    sta vecjmp+1
    jsr call_util
    jmp mark_dirty

; A = page: draw its deferred fill or copy and its records, now
materialize:
    tax
    lda pkind,x
    ora pend_lo,x
    ora pend_hi,x
    bne @go
    rts
@go:
    txa
    pha                     ; [p]
    jsr get_pc
    lda tmp0
    pha
    lda tmp1
    pha
    lda work_page
    pha                     ; [p][pc lo][pc hi][work_page]
    tsx
    lda $0104,x
    jsr before_write        ; pages that still need this one as it is
    tsx
    lda $0104,x
    sta mat_p
    sta work_page
    jsr map_work
    ldx mat_p
    lda pkind,x
    beq @ops
    cmp #1
    bne @copy
    lda cur_plan            ; the fill colour in the colours of now, like
    jsr ensure_plan         ; the shapes drawn over it
    ldx mat_p
    lda pfa,x
    jsr color_planes
    ldx mat_p
    lda #0
    sta pkind,x
    txa
    jsr fill_page
    jmp @ops
@copy:
    lda pfa,x
    sta tmp6
    stx tmp7
    lda #0
    sta pkind,x
    jsr copy_page
@ops:
    ldx mat_p
    lda pend_lo,x
    sta mat_end
    lda pend_hi,x
    sta mat_end+1
    lda #0
    sta pend_lo,x
    sta pend_hi,x
    sta mat_off
    sta mat_off+1
@rec:
    lda mat_off
    cmp mat_end
    bne @one
    lda mat_off+1
    cmp mat_end+1
    beq @done
@one:
    lda mat_off
    sta ptr0
    lda mat_off+1
    clc
    adc #$70
    sta ptr0+1
    ldy #9
@cp:
    lda (ptr0),y
    sta xrec,y
    dey
    bpl @cp
    lda mat_off
    clc
    adc #10
    sta mat_off
    bcc @x
    inc mat_off+1
@x:
    jsr exec_xrec
    jmp @rec
@done:
    pla
    sta work_page
    jsr map_work
    pla
    sta tmp1
    pla
    sta tmp0
    jsr set_pc
    pla
    rts

materialize_all:
    lda #1
    jsr materialize
    lda #2
    jsr materialize
    lda #3
    jmp materialize

; about to change page 0 directly
page0_write:
    lda #0
; A = page about to change: first draw the pages that depend on it as it is
; now (a deferred copy of it; for page 0, any page with records, which may
; read page 0 through copy-from-page-0 fills)
before_write:
    cmp up_page             ; never change a page while it is being sent
    bne @free
    ldx up_state
    bne before_write
    ldx flip_pend
    bne before_write
@free:
    pha                     ; [P]
    lda #3
@l:
    pha                     ; [P][q]
    tsx
    lda $0101,x
    tay
    cmp $0102,x
    beq @next
    lda pkind,y
    cmp #2
    bne @p0
    lda pfa,y
    cmp $0102,x
    bne @p0
    tya
    jsr materialize
    jmp @next
@p0:
    lda $0102,x
    bne @next
    lda pend_lo,y
    ora pend_hi,y
    beq @next
    tya
    jsr materialize
@next:
    pla
    sec
    sbc #1
    bpl @l
    pla
    rts

; NES colours of palette pal_req -> pal_next (shown at the flip)
load_palette:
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

op_string:
    jsr fetchw
    lda tmp0
    sta stage+1
    lda tmp1
    sta stage+2
    jsr fetchb
    sta stage+3
    jsr fetchb
    sta stage+4
    jsr fetchb
    sta stage+5
    lda #0                  ; record type 0: text
    sta stage
    jmp draw_lazy

op_sound:                   ; a sound effect: synthesised on pulse/triangle (no static noise)
    jsr fetchw
    lda tmp0
    sta m1
    lda tmp1
    sta m1+1
    jsr fetchb              ; frequency index 0-39
    sta tmp2
    jsr fetchb              ; volume 0-63 (0 stops channel)
    sta tmp3
    jsr fetchb              ; channel 0-3
    and #3
    sta tmp4
    lda #<util_sound
    sta vecjmp
    lda #>util_sound
    sta vecjmp+1
    jmp call_util

op_music:                   ; start a module, change its tempo, or stop
    jsr fetchw
    lda tmp0
    sta m1
    lda tmp1
    sta m1+1
    jsr fetchw
    lda tmp0
    sta m2
    lda tmp1
    sta m2+1
    jsr fetchb
    sta tmp4
    jsr get_pc
    lda tmp0
    pha
    lda tmp1
    pha
    lda #<util_music
    sta vecjmp
    lda #>util_music
    sta vecjmp+1
    jsr call_util
    pla
    sta tmp1
    pla
    sta tmp0
    jmp set_pc

op_resource:
    jsr fetchw
    lda tmp1
    cmp #>16001
    bcc @low
    bne @part
    lda tmp0
    cmp #<16001
    bcc @low
@part:
    lda tmp0
    sec
    sbc #<16000
    sta req_part
    lda #2                  ; end this thread's turn
    sta brk_flag
    rts
@low:
    lda tmp1
    bne @r                  ; resource numbers above 255 aren't bitmaps
    lda tmp0
    beq @r
    pha
    jsr page0_write
    pla
    sta tmp2
    jsr get_pc
    lda tmp0
    pha
    lda tmp1
    pha
    lda #<util_load_bitmap
    sta vecjmp
    lda #>util_load_bitmap
    sta vecjmp+1
    jsr call_util
    pla
    sta tmp1
    pla
    sta tmp0
    jmp set_pc
@r:
    rts

; ================================================================ drawing ops
op_draw_cine:
    jsr fetchb
    sta tmp0
    lda opcode              ; offset = ((op << 8) | b) << 1
    asl tmp0
    rol a
    sta tmp1
    jsr fetchb
    sta ptx
    lda #0
    sta ptx+1
    jsr fetchb
    sta pty
    lda #0
    sta pty+1
    lda pty                 ; y > 199: y = 199, x += y - 199
    cmp #200
    bcc @y
    sec
    sbc #199
    clc
    adc ptx
    sta ptx
    bcc @c
    inc ptx+1
@c:
    lda #199
    sta pty
@y:
    lda #64
    sta zoom
    lda #0
    sta zoom+1
    lda cin_base
    jmp draw_shape_lazy

op_draw_sprite:
    jsr fetchw              ; offset << 1
    asl tmp0
    rol tmp1
    lda tmp0
    pha
    lda tmp1
    pha
    ; x
    jsr fetchb
    sta ptx
    lda #0
    sta ptx+1
    lda opcode
    and #$20
    bne @x8
    lda opcode
    and #$10
    bne @xvar
    lda ptx                 ; 16-bit immediate
    sta ptx+1
    jsr fetchb
    sta ptx
    jmp @y
@xvar:
    ldx ptx
    lda var_lo,x
    sta ptx
    lda var_hi,x
    sta ptx+1
    jmp @y
@x8:
    lda opcode
    and #$10
    beq @y
    inc ptx+1               ; + $100
@y:
    jsr fetchb
    sta pty
    lda #0
    sta pty+1
    lda opcode
    and #$08
    bne @z
    lda opcode
    and #$04
    bne @yvar
    lda pty
    sta pty+1
    jsr fetchb
    sta pty
    jmp @z
@yvar:
    ldx pty
    lda var_lo,x
    sta pty
    lda var_hi,x
    sta pty+1
@z:
    lda #64
    sta zoom
    lda #0
    sta zoom+1
    lda cin_base
    sta tmp7
    lda opcode
    and #$02
    bne @z2
    lda opcode
    and #$01
    beq @zd
    jsr fetchb
    tax
    lda var_lo,x
    sta zoom
    lda var_hi,x
    sta zoom+1
    jmp @zd
@z2:
    lda opcode
    and #$01
    beq @z8
    lda vid2_base
    sta tmp7
    jmp @zd
@z8:
    jsr fetchb
    sta zoom
@zd:
    pla
    sta tmp1
    pla
    sta tmp0
    lda tmp7
    jmp draw_shape_lazy

; A = first bank of the segment, tmp0/tmp1 = offset; draw shape at ptx/pty
draw_at:
    sta pseg
    jsr seek_poly
    lda #$FF
    sta color
    jsr draw_shape
    jsr mark_dirty
    lda sh8                 ; a copy-from-page-0 fill may have left RAM at $8000
    and #$80
    bne @a
    jmp map_code_banks
@a:
    lda code_cur
    clc
    adc #1
    ora #ROM
    sta shA
    sta MMC5_BANKA
    rts

; polygon pointer = segment pseg + offset tmp0/tmp1 (mapped at $A000-$BFFF)
seek_poly:
    lda tmp1
    lsr a
    lsr a
    lsr a
    lsr a
    lsr a
    clc
    adc pseg
    sta pbank
    ora #ROM
    sta shA
    sta MMC5_BANKA
    lda tmp1
    and #$1F
    ora #$A0
    sta pp+1
    lda tmp0
    sta pp
    rts

pfetch:                     ; next polygon byte -> A (keeps X)
    ldy #0
    lda (pp),y
    inc pp
    bne @r
    inc pp+1
    ldy pp+1
    cpy #$C0
    bne @r
    ldy #$A0
    sty pp+1
    inc pbank
    pha
    lda pbank
    ora #ROM
    sta shA
    sta MMC5_BANKA
    pla
@r:
    rts

; A = byte -> tmp0/tmp1 = byte * zoom / 64
mulzoom:
    sta tmp0
    lda zoom+1
    bne @mul
    lda zoom
    cmp #64
    bne @mul
    lda #0
    sta tmp1
    rts
@mul:
    lda tmp0
    sta m1
    lda #0
    sta m1+1
    lda zoom
    sta m2
    lda zoom+1
    sta m2+1
    jsr umul16
    ; >> 6 as << 2 then drop a byte
    asl prod
    rol prod+1
    rol prod+2
    rol prod+3
    asl prod
    rol prod+1
    rol prod+2
    rol prod+3
    lda prod+1
    sta tmp0
    lda prod+2
    sta tmp1
    lda prod+3
    sta tmp2
    rts

; unsigned m1 x m2 -> prod (32 bit), MMC5 8x8 hardware multiplier ($5205/$5206)
umul16:
    lda m1
    sta $5205
    lda m2
    sta $5206
    lda $5205
    sta prod
    lda $5206
    sta prod+1
    lda #0
    sta prod+2
    sta prod+3
    lda m1+1
    bne @full
    lda m2+1
    bne @half
    rts
@half:                      ; m1 < 256: m1 x m2hi is all that is left
    sta $5206
    lda $5205
    clc
    adc prod+1
    sta prod+1
    lda $5206
    adc #0
    sta prod+2
    rts
@full:
    lda m2+1                ; m1lo x m2hi
    sta $5206
    lda $5205
    clc
    adc prod+1
    sta prod+1
    lda $5206
    adc prod+2
    sta prod+2
    bcc @c1
    inc prod+3
@c1:
    lda m1+1                ; m1hi x m2hi
    sta $5205
    lda $5205
    clc
    adc prod+2
    sta prod+2
    lda $5206
    adc prod+3
    sta prod+3
    lda m2                  ; m1hi x m2lo
    sta $5206
    lda $5205
    clc
    adc prod+1
    sta prod+1
    lda $5206
    adc prod+2
    sta prod+2
    bcc @r
    inc prod+3
@r:
    rts

; ---------------------------------------------------------------- shapes
draw_shape:
    jsr pfetch
    cmp #$C0
    bcc @parts
    ldx color
    bpl @fill
    and #$3F
    sta color
@fill:
    jmp fill_polygon
@parts:
    and #$3F
    cmp #2
    beq @h
    rts
@h:
    ; origin = point - (bx, by) * zoom
    jsr pfetch
    jsr mulzoom
    sec
    lda ptx
    sbc tmp0
    sta ptx
    lda ptx+1
    sbc tmp1
    sta ptx+1
    jsr pfetch
    jsr mulzoom
    sec
    lda pty
    sbc tmp0
    sta pty
    lda pty+1
    sbc tmp1
    sta pty+1
    jsr pfetch
    sta tmp6                ; children - 1
@child:
    lda zoom+1              ; zoom 1 and the child's bytes well before the
    bne @cslow              ; end of the bank window: read them in place
    lda zoom
    cmp #64
    bne @cslow
    lda pp+1
    cmp #$BF
    bcs @cslow
    lda tmp6
    pha
    lda ptx
    pha
    lda ptx+1
    pha
    lda pty
    pha
    lda pty+1
    pha
    ldy #0
    lda (pp),y
    sta tmp5                ; offset hi (with flag)
    iny
    lda (pp),y
    sta tmp4
    iny
    lda (pp),y
    clc
    adc ptx
    sta ptx
    bcc @cx
    inc ptx+1
@cx:
    iny
    lda (pp),y
    clc
    adc pty
    sta pty
    bcc @cy
    inc pty+1
@cy:
    lda #$FF
    sta color
    lda tmp5
    bpl @cnc
    iny
    lda (pp),y
    and #$7F
    sta color
    iny
@cnc:
    iny
    tya
    clc
    adc pp
    sta pp
    bcc @nocol
    inc pp+1
    bne @nocol
@cslow:
    jsr pfetch
    sta tmp5                ; offset hi (with flag)
    jsr pfetch
    sta tmp4
    ; save state: origin, count, data pointer
    lda tmp6
    pha
    lda ptx
    pha
    lda ptx+1
    pha
    lda pty
    pha
    lda pty+1
    pha
    jsr pfetch
    jsr mulzoom
    clc
    lda ptx
    adc tmp0
    sta ptx
    lda ptx+1
    adc tmp1
    sta ptx+1
    jsr pfetch
    jsr mulzoom
    clc
    lda pty
    adc tmp0
    sta pty
    lda pty+1
    adc tmp1
    sta pty+1
    lda #$FF
    sta color
    lda tmp5
    bpl @nocol
    jsr pfetch
    and #$7F
    sta color
    jsr pfetch
@nocol:
    lda pp
    pha
    lda pp+1
    pha
    lda pbank
    pha
    lda tmp4                ; offset = (off & $7FFF) << 1
    asl a
    sta tmp0
    lda tmp5
    rol a
    sta tmp1
    jsr seek_poly
    jsr draw_shape
    pla
    sta pbank
    ora #ROM
    sta shA
    sta MMC5_BANKA
    pla
    sta pp+1
    pla
    sta pp
    pla
    sta pty+1
    pla
    sta pty
    pla
    sta ptx+1
    pla
    sta ptx
    pla
    sta tmp6
    dec tmp6
    lda tmp6
    cmp #$FF
    beq @hdone
    jmp @child
@hdone:
    rts

; ---------------------------------------------------------------- polygons
fill_polygon:
    lda zoom+1              ; zoom 1 and not at the end of the bank window:
    bne @bslow              ; the box is the two bytes as they are
    lda zoom
    cmp #64
    bne @bslow
    lda pp+1
    cmp #$BF
    bcs @bslow
    ldy #0
    sty bbw+1
    sty bbh+1
    lda (pp),y
    sta bbw
    iny
    lda (pp),y
    sta bbh
    lda pp
    clc
    adc #2
    sta pp
    bcc @box
    inc pp+1
    bne @box
@bslow:
    jsr pfetch
    jsr mulzoom
    lda tmp0
    sta bbw
    lda tmp1
    sta bbw+1
    jsr pfetch
    jsr mulzoom
    lda tmp0
    sta bbh
    lda tmp1
    sta bbh+1
@box:
    ; x1 = ptx - bbw/2, y1 = pty - bbh/2
    lda bbw+1
    lsr a
    sta tmp1
    lda bbw
    ror a
    sta tmp0
    sec
    lda ptx
    sbc tmp0
    sta px1
    lda ptx+1
    sbc tmp1
    sta px1+1
    ; cull: x1 > 319 or x1 + bbw < 0 (x2 = ptx + bbw/2)
    lda px1+1
    bmi @x1ok
    lda px1
    cmp #<320
    lda px1+1
    sbc #>320
    bcc @x1ok
    rts
@x1ok:
    clc
    lda ptx
    adc tmp0
    lda ptx+1
    adc tmp1
    bpl @x2ok
    rts
@x2ok:
    lda bbh+1
    lsr a
    sta tmp1
    lda bbh
    ror a
    sta tmp0
    sec
    lda pty
    sbc tmp0
    sta py1
    lda pty+1
    sbc tmp1
    sta py1+1
    bmi @y1ok
    lda py1
    cmp #200
    lda py1+1
    sbc #0
    bcc @y1ok
    rts
@y1ok:
    clc
    lda pty
    adc tmp0
    lda pty+1
    adc tmp1
    bpl @y2ok
    rts
@y2ok:
    jsr pfetch
    sta nv
    and #1
    beq @even
    rts
@even:
    lda nv
    cmp #65
    bcc @nvok
    lda #64
    sta nv
@nvok:
    ; zoom 1 (64) and every point byte before the end of the polygon bank's
    ; window: read the points with (pp),y and add them in place, no calls
    lda zoom+1
    bne @slowv
    lda zoom
    cmp #64
    bne @slowv
    lda pp+1
    cmp #$BF
    bcc @fastv
    lda nv
    asl a
    adc pp                  ; carry clear (nv <= 64)
    bcs @slowv
@fastv:
    ldy #0
    ldx #0
@fv:
    stx qi
    lda (pp),y              ; x = (x1 + vx) >> 1
    iny
    clc
    adc px1
    sta tmp2
    lda px1+1
    adc #0
    cmp #$80
    ror a
    sta vx_hi,x
    lda tmp2
    ror a
    sta vx_lo,x
    lda (pp),y              ; y = scale_y(y1 + vy)
    iny
    clc
    adc py1
    tax
    lda py1+1
    adc #0
    bne @fgen
    lda ytab,x
    ldx qi
    sta vy_lo,x
    lda #0
    sta vy_hi,x
@fn:
    inx
    cpx nv
    bne @fv
    tya                     ; pp += 2 * nv (stays below $C000)
    clc
    adc pp
    sta pp
    bcc @colour
    inc pp+1
    bne @colour
@fgen:
    sta tmp1
    stx tmp0
    jsr scale_y             ; keeps Y
    ldx qi
    lda tmp0
    sta vy_lo,x
    lda tmp1
    sta vy_hi,x
    jmp @fn
@slowv:
    ldx #0
@vert:
    stx qi
    jsr pfetch
    jsr mulzoom
    ldx qi
    clc                     ; x = (x1 + vx) >> 1
    lda px1
    adc tmp0
    sta tmp2
    lda px1+1
    adc tmp1
    cmp #$80
    ror a
    sta vx_hi,x
    lda tmp2
    ror a
    sta vx_lo,x
    jsr pfetch
    jsr mulzoom
    clc
    lda py1
    adc tmp0
    sta tmp0
    lda py1+1
    adc tmp1
    sta tmp1
    jsr scale_y
    ldx qi
    lda tmp0
    sta vy_lo,x
    lda tmp1
    sta vy_hi,x
    inx
    cpx nv
    bne @vert
@colour:
    lda color
    cmp #$10
    beq @blend
    cmp #$11
    beq @copy
    and #$0F
    jsr color_planes
    lda #0
    sta mode
    jmp @shape
@blend:
    lda #1
    sta mode
    jmp @shape
@copy:
    lda work_page
    bne @cp
    rts                     ; copying page 0 onto itself does nothing
@cp:
    lda #0                  ; page 0 at $8000 while this polygon fills
    sta sh8
    sta MMC5_BANK8
    lda #2
    sta mode
@shape:
    ; a point: 4 vertices, bbw 0, bbh <= 1
    lda nv
    cmp #4
    bne @strip
    lda bbw
    ora bbw+1
    bne @strip
    lda bbh+1
    bne @strip
    lda bbh
    cmp #2
    bcs @strip
    lda ptx+1               ; x/2
    cmp #$80
    ror a
    bne @off
    lda ptx
    ror a
    sta sx1
    sta sx2
    cmp #SCR_W
    bcs @off
    lda pty
    sta tmp0
    lda pty+1
    sta tmp1
    jsr scale_y
    lda tmp1
    bne @off
    lda tmp0
    cmp #SCR_H
    bcs @off
    sta spy
    lda #ROM|UTIL_BANK      ; rasteriser tables at $A000 while drawing
    sta shA
    sta MMC5_BANKA
    jsr span
    jmp @poly_done
@off:
    rts
@strip:
    lda #ROM|UTIL_BANK      ; rasteriser tables at $A000 while drawing
    sta shA
    sta MMC5_BANKA
    jsr quad_strip
@poly_done:
    lda pbank
    ora #ROM
    sta shA
    sta MMC5_BANKA
    rts

; colour index (0-15) -> c0/c1 plane bytes from the part's LUT
color_planes:               ; colour index (0-15) -> plane bytes (even lines c0/c1,
    and #$0F                ; odd lines co0/co1: a checkerboard of the colour's two
    cmp cp_key              ; indices when the converter dithers it) and cpal
    bne @new
    lda ce0                 ; same colour, same plan as last time: all is set
    sta c0
    lda ce1
    sta c1
    rts
@new:
    sta cp_key
    tax
    lda lut,x
    and #$C0
    sta cpal
    lda lut,x
    and #3
    sta cpa                ; index on even pixels of even lines
    lda lut2,x
    sta cpb                ; the other index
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
    txa                     ; the palette a tile takes when this colour
    asl a                   ; crosses it, per palette the tile has now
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

; tmp0/tmp1 (signed VM y) -> tmp0/tmp1 = y * 123 / 256 (VM 200 lines -> 96)
scale_y:
    lda tmp1
    bne @gen
    ldx tmp0
    lda ytab,x
    sta tmp0
    rts
@gen:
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
    lda tmp0
    sta m1
    lda tmp1
    sta m1+1
    lda #123
    sta m2
    lda #0
    sta m2+1
    jsr umul16
    lda prod+1
    sta tmp0
    lda prod+2
    sta tmp1
    lda sign
    bpl @r
    sec
    lda #0
    sbc tmp0
    sta tmp0
    lda #0
    sbc tmp1
    sta tmp1
@r:
    rts

; ---------------------------------------------------------------- quad strip
; Vertices run down the right side (0, 1, ...) and up the left (nv-1, nv-2, ...);
; each pair of steps is a slice whose edges share a height.
quad_strip:
    lda #0
    sta qi
    ldx nv
    dex
    stx qj
    ; yrow = min(vy[0], vy[nv-1])
    lda vy_lo
    sta yrow
    lda vy_hi
    sta yrow+1
    lda vy_lo,x
    cmp yrow
    lda vy_hi,x
    sbc yrow+1
    bvc @nv1
    eor #$80
@nv1:
    bpl @slice
    lda vy_lo,x
    sta yrow
    lda vy_hi,x
    sta yrow+1
@slice:
    lda nv
    sec
    sbc #2
    sta nv
    bne @go
    jmp @done
@go:
    ; right edge: v[qi] -> v[qi+1], left edge: v[qj] -> v[qj-1]
    ldx qi
    lda vy_lo+1,x
    sec
    sbc vy_lo,x
    sta hh
    lda vy_hi+1,x
    sbc vy_hi,x
    sta hh+1
    bpl @hpos
    lda #0
    sta hh
    sta hh+1
@hpos:
    lda hh
    ora hh+1
    bne @tall
    jmp @nexts
@tall:
    ; skip the slice if it ends above the screen
    clc
    lda yrow
    adc hh
    sta tmp0
    lda yrow+1
    adc hh+1
    bmi @above
    ora tmp0
    bne @vis
@above:
    clc                     ; yrow += hh, then the next slice
    lda yrow
    adc hh
    sta yrow
    lda yrow+1
    adc hh+1
    sta yrow+1
    jmp @nexts
@vis:
    ; right edge start and step
    ldx qi
    lda #$80
    sta xr
    lda vx_lo,x
    sta xr+1
    lda vx_hi,x
    sta xr+2
    sec
    lda vx_lo+1,x
    sbc vx_lo,x
    sta tmp0
    lda vx_hi+1,x
    sbc vx_hi,x
    sta tmp1
    jsr edge_step
    lda tmp2
    sta sr
    lda tmp3
    sta sr+1
    lda tmp4
    sta sr+2
    ; left edge
    ldx qj
    lda #$80
    sta xl
    lda vx_lo,x
    sta xl+1
    lda vx_hi,x
    sta xl+2
    sec
    lda vx_lo-1,x
    sbc vx_lo,x
    sta tmp0
    lda vx_hi-1,x
    sbc vx_hi,x
    sta tmp1
    jsr edge_step
    lda tmp2
    sta sl
    lda tmp3
    sta sl+1
    lda tmp4
    sta sl+2
@row:
    lda yrow+1
    bpl @onscr
    jsr edge_adv            ; above the screen: step the edges only
    inc yrow
    bne @y2
    inc yrow+1
@y2:
    lda hh
    bne @h1
    dec hh+1
@h1:
    dec hh
    lda hh
    ora hh+1
    bne @row
    jmp @nexts
@ret:
    rts
@onscr:
    bne @ret                ; below
    lda yrow
    cmp #SCR_H
    bcs @ret
    sta spy
    ; rows drawn in this slice: min(hh, SCR_H - yrow)
    lda #SCR_H
    sec
    sbc yrow
    ldx hh+1
    bne @cnt
    cmp hh
    bcc @cnt
    lda hh
@cnt:
    sta rcnt
    clc
    adc yrow
    sta yrow                ; stays below 256
    sec
    lda hh
    sbc rcnt
    sta hh
    lda hh+1
    sbc #0
    sta hh+1
@line:
    ; left and right edge at this row, in order, clipped to 0-159
    lda xr+1
    cmp xl+1
    lda xr+2
    sbc xl+2
    bvc @o1
    eor #$80
@o1:
    bmi @sw
    lda xr+2                ; xr is the right end
    bmi @lstep              ; right end < 0: nothing on screen
    sta tmp3
    ldy xr+1
    ldx xl+1
    lda xl+2
    jmp @clip
@sw:
    lda xl+2                ; xl is the right end
    bmi @lstep
    sta tmp3
    ldy xl+1
    ldx xr+1
    lda xr+2
@clip:                      ; left A:X, right tmp3:Y
    beq @lok
    bpl @lstep              ; left >= 256
    ldx #0                  ; left < 0
    beq @lset
@lok:
    cpx #SCR_W
    bcs @lstep
@lset:
    stx sx1
    lda tmp3
    bne @rmax
    cpy #SCR_W
    bcc @rset
@rmax:
    ldy #SCR_W-1
@rset:
    sty sx2
    jsr span
@lstep:
    clc
    lda xl
    adc sl
    sta xl
    lda xl+1
    adc sl+1
    sta xl+1
    lda xl+2
    adc sl+2
    sta xl+2
    clc
    lda xr
    adc sr
    sta xr
    lda xr+1
    adc sr+1
    sta xr+1
    lda xr+2
    adc sr+2
    sta xr+2
    inc spy
    dec rcnt
    bne @line
    lda hh                  ; rows left: the slice runs off the bottom
    ora hh+1
    bne @done
@nexts:
    inc qi
    dec qj
    jmp @slice
@done:
    rts

; signed dx (tmp0/1) over hh rows -> step tmp2..tmp4 (16.8 fixed point)
edge_step:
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
    jmp @tab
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
    jmp @sign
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

; one row down for both edges (rows above the screen)
edge_adv:
    clc
    lda xl
    adc sl
    sta xl
    lda xl+1
    adc sl+1
    sta xl+1
    lda xl+2
    adc sl+2
    sta xl+2
    clc
    lda xr
    adc sr
    sta xr
    lda xr+1
    adc sr+1
    sta xr+1
    lda xr+2
    adc sr+2
    sta xr+2
    rts

; ---------------------------------------------------------------- spans
; Page layout in its 8 KB RAM bank at $6000: for each line, 20 bytes of
; plane 0 (one per tile column) then 20 bytes of plane 1; tile rows of 8 lines.
; span: sx1..sx2 (0-159, sx1 <= sx2) on line spy, colour from mode/c0/c1.
span:
    ldx spy                 ; odd lines take the other half of a dithered colour
    txa
    lsr a
    bcs @odd
    lda ce0
    sta c0
    lda ce1
    sta c1
    bcc @lr
@odd:
    lda co0
    sta c0
    lda co1
    sta c1
@lr:
    cpx dmin                ; drawn line range, for the page's dirty rows
    bcs @dm
    stx dmin
@dm:
    cpx dmax
    bcc @dx
    stx dmax
@dx:
    lda row_lo,x
    sta p0
    clc
    adc #TILES_W
    sta p1
    lda row_hi,x
    sta p0+1
    adc #0
    sta p1+1
    ldx sx1                 ; edge masks and tile columns (tables at $A000)
    lda lmask_x+UTIL_A,x
    sta lmask
    lda tile_x+UTIL_A,x
    sta tx1
    ldx sx2
    lda rmask_x+UTIL_A,x
    sta rmask
    lda tile_x+UTIL_A,x
    sta tx2
    ; tile palettes: lines 2 and 6 of each tile row change the palette of
    ; the tiles they cross by half a tile or more, to the one the colour plan
    ; gives for this colour over the tile's palette now (so a tile keeps the
    ; colours already in it where it can); blend keeps the tile's palette
    lda txt_any             ; text: glyphs are 1-pixel spans, so every line
    bne @tline              ; of them claims (a 3x4 glyph has no line 2 or 6
    lda spy                 ; of its own to count on)
    and #3
    cmp #2
    bne @nopal
@tline:
    lda mode
    cmp #1
    beq @nopal
    lda spy
    lsr a
    lsr a
    lsr a
    tax
    lda tile_row20,x
    sta tpp
    lda #>TILEPAL
    sta tpp+1
    lda mode
    bne @pcopy
    jsr span_tpal
    jmp @nopal
@pcopy:
    ldy tx1                     ; copy from page 0: its tiles' palettes come too
    lda tpp
    sta tps
    lda #>(TILEPAL+$2000)
    sta tps+1
@pc:
    lda (tps),y
    sta (tpp),y
    cpy tx2
    iny
    bcc @pc
@nopal:
    lda mode
    beq @solid
    cmp #1
    bne @copy
    jmp span_blend
@copy:
    jmp span_copy
@solid:
    ldy tx1
    cpy tx2
    bne @multi
    lda lmask               ; one byte
    and rmask
    sta tmp0
    jmp @edge
@multi:
    lda lmask
    sta tmp0
    lda (p0),y              ; left byte: bits in lmask take c0/c1
    eor c0
    and tmp0
    eor (p0),y
    sta (p0),y
    lda (p1),y
    eor c1
    and tmp0
    eor (p1),y
    sta (p1),y
    iny
@mid:
    cpy tx2
    beq @last
    lda c0
    sta (p0),y
    lda c1
    sta (p1),y
    iny
    bne @mid
@last:
    lda rmask
    sta tmp0
@edge:                      ; byte y: bits in tmp0 take c0/c1
    lda (p0),y
    eor c0
    and tmp0
    eor (p0),y
    sta (p0),y
    lda (p1),y
    eor c1
    and tmp0
    eor (p1),y
    sta (p1),y
    rts

; tile palettes for a solid span on line 2 or 6 of its tile row (tpp set):
; the tiles it covers by 4 pixels or more take the colour's next palette for
; the palette they have (cnx), so a thin edge leaves its tiles as they are
span_tpal:
    lda tx1
    cmp tx2
    bne @wide
    lda txt_any             ; text: any glyph pixel claims its tile
    bne @one
    lda sx2                 ; one tile: 4 pixels or more of it
    sec
    sbc sx1
    cmp #3
    bcc @none
@one:
    ldy tx1
    sty tmp0
    jmp @go
@wide:
    ldy tx1
    lda sx1
    and #7
    cmp #5
    bcc @l                  ; left tile: covered from pixel 0-4
    iny
@l:
    ldx tx2
    lda sx2
    and #7
    cmp #3
    bcs @r                  ; right tile: covered to pixel 3-7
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
    lda (tpp),y             ; palette << 6 (and bank bits) -> 0-3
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

span_blend:                 ; the original sets colour bit 3; here: plane 1 on
    ldy tx1
    cpy tx2
    bne @multi
    lda lmask
    and rmask
    ora (p1),y
    sta (p1),y
    rts
@multi:
    lda lmask
    ora (p1),y
    sta (p1),y
    iny
@mid:
    cpy tx2
    beq @last
    lda #$FF
    sta (p1),y
    iny
    bne @mid
@last:
    lda rmask
    ora (p1),y
    sta (p1),y
    rts

span_copy:                  ; pixels from page 0, mapped at $8000
    lda p0
    sta s0
    lda p0+1
    clc
    adc #$20
    sta s0+1
    lda p1
    sta s1
    lda p1+1
    clc
    adc #$20
    sta s1+1
    ldy tx1
    cpy tx2
    bne @multi
    lda lmask
    and rmask
    sta tmp0
    jmp @edge
@multi:
    lda lmask
    sta tmp0
    jsr @edge
    iny
@mid:
    cpy tx2
    beq @last
    lda (s0),y
    sta (p0),y
    lda (s1),y
    sta (p1),y
    iny
    bne @mid
@last:
    lda rmask
    sta tmp0
@edge:
    lda (p0),y
    eor (s0),y
    and tmp0
    eor (p0),y
    sta (p0),y
    lda (p1),y
    eor (s1),y
    and tmp0
    eor (p1),y
    sta (p1),y
    rts

; ---------------------------------------------------------------- pages
; fill page A with c0/c1
fill_page:                  ; A = page, colour in c0/c1
    sta sh6                 ; shadow first: the upload IRQ restores the bank from it
    sta MMC5_BANK6
    jsr touch_all
    pha
    jsr invalidate
    pla
    tax
    lda #$FF
    sta pdsrc,x
    lda #<util_fill_fast    ; the unrolled fill lives in the util bank
    sta vecjmp
    lda #>util_fill_fast
    sta vecjmp+1
    jsr call_util
    jmp map_work

; copy page tmp6 -> tmp7. If tmp7 still holds a copy of tmp6 (nothing has
; changed tmp6 since), only the tile rows drawn on since are copied back.
copy_page:
    lda tmp6
    cmp tmp7
    beq @r
    lda tmp7
    jsr invalidate          ; pages copied from tmp7 are stale now
    ldx tmp7
    lda pdsrc,x
    cmp tmp6
    bne @full
    lda pdirty_lo,x
    sta cm_lo
    lda pdirty_hi,x
    sta cm_hi
    jmp @go
@full:
    lda #$FF
    sta cm_lo
    lda #$0F
    sta cm_hi
@go:
    lda cm_lo
    sta hr
    lda cm_hi
    sta hr+1
    lda tmp7
    jsr touch_rows
    ldx tmp7
    lda tmp6
    sta pdsrc,x
    lda #0
    sta pdirty_lo,x
    sta pdirty_hi,x
    lda tmp6
    sta sh6
    sta MMC5_BANK6
    lda tmp7
    sta sh8
    sta MMC5_BANK8
    jsr copy_rows
    jsr map_code_banks
    jmp map_work
@r:
    rts

; copy the tile rows set in cm_lo/cm_hi from the page at $6000 to the page at $8000
copy_rows:
    ldy #0
@l:
    lsr cm_hi
    ror cm_lo
    bcc @n
    tya
    asl a
    tax
    lda copy_row_tab,x
    sta cjmp
    lda copy_row_tab+1,x
    sta cjmp+1
    jsr @go
@n:
    iny
    cpy #12
    bne @l
    rts
@go:
    jmp (cjmp)

; A = page about to change: pages that hold a copy of it can't be patched up any more
invalidate:                 ; keeps A and Y
    ldx #3
@l:
    cmp pdsrc,x
    bne @n
    pha
    lda #$FF
    sta pdsrc,x
    pla
@n:
    dex
    bpl @l
    rts

; lines dmin..dmax of the page at $6000 were drawn on: mark their tile rows
mark_dirty:
    lda dmax
    cmp dmin
    bcc @none
    lsr a
    lsr a
    lsr a
    sta cm_hi               ; last row (cm_* are free outside copy_page)
    lda sh6
    jsr invalidate
    ldx sh6
    lda #0
    sta hr
    sta hr+1
    lda dmin
    lsr a
    lsr a
    lsr a
    tay
@r:
    lda hr
    ora rowbit_lo,y
    sta hr
    lda hr+1
    ora rowbit_hi,y
    sta hr+1
    cpy cm_hi
    iny
    bcc @r
    lda pdirty_lo,x
    ora hr
    sta pdirty_lo,x
    lda pdirty_hi,x
    ora hr+1
    sta pdirty_hi,x
    txa
    jsr touch_rows
    lda #$FF
    sta dmin
    lda #0
    sta dmax
@none:
    rts

; copy page tmp6 -> tmp7 shifted down by VAR_SCROLL_Y lines
copy_page_scroll:
    lda tmp6
    cmp tmp7
    beq @x
    lda var_lo+VAR_SCROLL_Y
    sta tmp0
    lda var_hi+VAR_SCROLL_Y
    sta tmp1
    ; -199..199 only
    bmi @neg
    bne @x
    lda tmp0
    cmp #200
    bcs @x
    jmp @ok
@x:
    rts
@neg:
    cmp #$FF
    bne @x
    lda tmp0
    cmp #<(-199)
    bcc @x
@ok:
    lda tmp7
    jsr touch_all
    jsr invalidate
    ldx tmp7
    lda #$FF
    sta pdsrc,x
    jsr scale_y
    lda tmp0
    sta tmp5                ; dy (signed byte)
    lda tmp6
    sta sh6
    sta MMC5_BANK6
    lda tmp7
    sta sh8
    sta MMC5_BANK8
    ldx #0                  ; destination line
@line:
    txa
    sec
    sbc tmp5                ; source line = dest - dy
    bmi @skip
    cmp #SCR_H
    bcs @skip
    tay
    lda row_lo,y
    sta s0
    lda row_hi,y
    sta s0+1
    lda row_lo,x
    sta p0
    lda row_hi,x
    clc
    adc #$20
    sta p0+1
    ldy #TILES_W*2-1
@b:
    lda (s0),y
    sta (p0),y
    dey
    bpl @b
@skip:
    inx
    cpx #SCR_H
    bne @line
    ; tile palette rows, moved by the nearest whole number of tile rows
    lda tmp5
    clc
    adc #4
    cmp #$80
    ror a
    cmp #$80
    ror a
    cmp #$80
    ror a
    sta tmp4                ; dr (signed)
    ldx #0                  ; destination tile row
@trow:
    txa
    sec
    sbc tmp4
    bmi @tskip
    cmp #12
    bcs @tskip
    tay
    lda tile_row20,y
    sta s0
    lda #>TILEPAL
    sta s0+1
    lda tile_row20,x
    sta p0
    lda #>(TILEPAL+$2000)
    sta p0+1
    ldy #TILES_W-1
@tb:
    lda (s0),y
    sta (p0),y
    dey
    bpl @tb
@tskip:
    inx
    cpx #12
    bne @trow
    jsr map_code_banks
    jmp map_work
@r:
    rts

.include "gen/fastpage.inc"

; ================================================================ tables
.segment "RODATA"
tile_row20: .byte 0, 20, 40, 60, 80, 100, 120, 140, 160, 180, 200, 220
rowbit_lo: .byte $01, $02, $04, $08, $10, $20, $40, $80, 0, 0, 0, 0
rowbit_hi: .byte 0, 0, 0, 0, 0, 0, 0, 0, $01, $02, $04, $08
.include "gen/tables.inc"

.segment "VECTORS"
    .word nmi, reset, irq
