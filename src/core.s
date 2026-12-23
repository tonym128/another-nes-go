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
    ldx #0                  ; IRQ turns rendering off mid-frame, leaving OAMADDR non-zero
    stx $2003               ; reset OAMADDR=0 before OAM DMA (required on real 2C02 / Mesen 2)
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
    ldx #0                  ; $3F00 universal backdrop = pal_cur[0]
@wp:
    lda pal_cur,x
    sta PPUDATA
    inx
    cpx #16
    bne @wp
    lda pal_cur             ; $3F10 mirrors $3F00: preserve dynamic backdrop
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
    jsr UPLOAD_ORG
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
    stx SKIP_OAM*256+SKIP_DSPR*4+1     ; the digit's tile (OAM byte 1)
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
; Line IRQ_LINE: the window is done. Turn rendering off and upload up to
; UP_CHUNKS dirty 5-tile chunks (80 bytes each) into the hidden pattern table.
irq:
    pha
    txa
    pha
    tya
    pha
    lda MMC5_IRQST          ; acknowledge
    ; No palette write here: the backdrop (palette 0, colour 0) has been
    ; black since reset, so the dots below the window show black as soon as
    ; rendering goes off — no grey strip on the IRQ line.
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
    lda #UP_BUDGET          ; 27 at WIN_ROW=8: 3/new run, 2/cont chunk (chained JMP in upload0..2)
    sta up_state
    lda shown_pt
    eor #1
    asl a
    asl a
    asl a
    asl a
    pha                     ; [irq_pt] computed once per IRQ (saves ~24 cyc/row)
    bit PPUSTATUS           ; reset $2006 latch once (rendering is off)
@row:
    ldx up_next             ; lowest row (0..11) still to inspect
@find:
    cpx #12
    bcc @fin_no
    jmp @fin
@fin_no:
    txa
    lsr a                   ; C = row & 1, A = byte index (0..5)
    tay
    lda up_chunks,y
    bcs @f_odd
    and #$0F
    bne @got_nib
    inx
    bne @find
@f_odd:
    lsr a
    lsr a
    lsr a
    lsr a
    bne @got_nib
    inx
    bne @find
@got_nib:
    sta irq_nib
    stx up_next
    lda up_state
    cmp #3                  ; need >= 3 units (1 header + 2 chunk) to start a run
    bcs @run_ok
    pla
    jmp @more
@run_ok:
    sec
    sbc #1
    lsr a                   ; max chunks affordable (1..13)
    sta irq_ch              ; temp: max_k
    ldx irq_nib
    lda nib_ch0,x           ; ch0 (0..3)
    pha                     ; [irq_pt][ch0]
    lda nib_len,x           ; contiguous run len (1..4)
    cmp irq_ch
    bcc @len_ok
    beq @len_ok
    ; capped mid-run: clear only max_k bits starting at ch0
    lda irq_ch
    tay
    sta cjmp_irq            ; temp: len
    pla
    tax
    pha                     ; keep [irq_pt][ch0]
@cap_clr:
    lda irq_nib
    and chunk_clr_lo,x
    sta irq_nib
    inx
    dey
    bne @cap_clr
    jmp @have_run
@len_ok:
    sta cjmp_irq            ; temp: len
    lda nib_rem,x           ; leftover non-contiguous bits
    sta irq_nib
@have_run:
    lda up_next
    lsr a                   ; C = row & 1, A = byte index (0..5)
    tay
    lda irq_nib
    bcs @wr_odd
    sta irq_ch
    lda up_chunks,y
    and #$F0
    ora irq_ch
    sta up_chunks,y
    jmp @wr_done
@wr_odd:
    asl a
    asl a
    asl a
    asl a
    sta irq_ch
    lda up_chunks,y
    and #$0F
    ora irq_ch
    sta up_chunks,y
@wr_done:
    lda cjmp_irq            ; len (1..4)
    asl a
    sec                     ; subtract 2*len + 1 from up_state
    adc #0
    sta irq_ch
    lda up_state
    sec
    sbc irq_ch
    sta up_state
    ldx up_next             ; current row (0..11)
    lda irq_nib
    bne @stay_row
    inc up_next             ; row complete after this run
@stay_row:
    pla
    tay                     ; Y = ch0 (0..3)
    lda cjmp_irq            ; save len in irq_ch
    sta irq_ch
    lda row_ubank,x
    sta MMC5_BANKA
    tya
    asl a
    clc
    adc row_uentry,x
    adc #>UPLOAD_ORG
    sta cjmp_irq+1
    lda #0
    sta cjmp_irq
    pla                     ; irq_pt
    pha                     ; keep [irq_pt] on stack
    ora row_ppuhi,x
    pha
    lda row_ppulo,x
    clc
    adc chunk_p80,y
    tay
    pla
    adc #0
    sta PPUADDR
    sty PPUADDR
    ldx irq_ch              ; X = len (1..4); upload chunk chain uses DEX; BEQ +3; JMP next
    jsr @go
    lda up_state
    cmp #3
    bcc @chk_rem
    jmp @row
@chk_rem:
    pla                     ; discard [irq_pt]
    lda up_chunks
    ora up_chunks+1
    ora up_chunks+2
    ora up_chunks+3
    ora up_chunks+4
    ora up_chunks+5
    bne @more
    beq @fin_popped
@fin:
    pla                     ; discard [irq_pt]
@fin_popped:
    lda sub_pend            ; subtitle tiles (128 B ≈ 2.3 chunks) go with the last pass
    beq @flip
    lda up_state
    cmp #7                  ; need ~7 units (~1,770 cyc >= 1,664 cyc) for subtitle tiles
    bcc @more
    lda #0
    sta sub_pend
    sta MMC5_BANK6          ; page 0's bank holds them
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

; per tile row: upload bank, entry high-byte offset from UPLOAD_ORG, and PPU offset
row_ubank:  .byte ROM|UPLOAD_BANK, ROM|UPLOAD_BANK, ROM|UPLOAD_BANK, ROM|UPLOAD_BANK
            .byte ROM|UPLOAD_BANK+1, ROM|UPLOAD_BANK+1, ROM|UPLOAD_BANK+1, ROM|UPLOAD_BANK+1
            .byte ROM|UPLOAD_BANK+2, ROM|UPLOAD_BANK+2, ROM|UPLOAD_BANK+2, ROM|UPLOAD_BANK+2
row_uentry: .byte $00, $08, $10, $18, $00, $08, $10, $18, $00, $08, $10, $18
row_ppulo:  .byte <0, <320, <640, <960, <1280, <1600, <1920, <2240, <2560, <2880, <3200, <3520
row_ppuhi:  .byte >0, >320, >640, >960, >1280, >1600, >1920, >2240, >2560, >2880, >3200, >3520
chunk_p80:  .byte 0, 80, 160, 240
nib_ch0:    .byte 0, 0, 1, 0, 2, 0, 1, 0, 3, 0, 1, 0, 2, 0, 1, 0
nib_len:    .byte 0, 1, 1, 2, 1, 1, 2, 3, 1, 1, 1, 2, 2, 1, 3, 4
nib_rem:    .byte 0, 0, 0, 0, 0, 4, 0, 0, 0, 8, 8, 8, 0,12, 0, 0
chunk_clr_lo: .byte $FE, $FD, $FB, $F7

; A = page: every chunk of every row changed (halves holding that page resend all)
touch_all:
    cmp hsrc
    bne @h1
    pha
    lda #$FF
    sta hchg
    sta hchg+1
    sta hchg+2
    sta hchg+3
    sta hchg+4
    sta hchg+5
    pla
@h1:
    cmp hsrc+1
    bne @r
    pha
    lda #$FF
    sta hchg+6
    sta hchg+7
    sta hchg+8
    sta hchg+9
    sta hchg+10
    sta hchg+11
    pla
@r:
    rts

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
    ldx #0
@run:
    lda th_pc_hi,x
    cmp #$FF
    beq @idle
@try:
    lda th_st,x
    bne @skip
    stx thread
    jsr run_thread
    ldx thread
    lda req_part
    cmp #$FF
    bne @endrun             ; a new part starts at once, like the original
@skip:
    inx
    cpx #64
    bne @run
    beq @endrun
@idle:
    lda th_pc_lo,x
    cmp #$FF
    bne @try
    inx
    cpx #64
    bne @run
@endrun:
    jsr read_input
    inc vmframes
    bne @vf
    inc vmframes+1
@vf:
    rts

; joypad -> the engine's input variables (body lives in util bank; keep entry label for harness)
read_input:
    lda #<util_read_input
    sta vecjmp
    lda #>util_read_input
    sta vecjmp+1
    jmp call_util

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
    lda ip+1                ; $A0xx (the next bank) counts on
    and #$3F
    clc
    adc tmp1
    sta tmp1
    rts

; Fast instructions run with Y = 1 (their first operand) and ip still on the
; opcode; they leave through vm_next with Y = their length, or vm_goto. The
; rest (optab entries at op_cold) are subroutines that read with fetchb.
run_thread:
    ldx thread
    lda #0
    sta csp
    lda th_pc_lo,x
    ldy th_pc_hi,x
    jmp vm_goto

vm_next:                    ; Y = instruction length
    tya
    clc
    adc ip
    sta ip
    bcs vm_carry
vm_op:
    ldy #0
    lda (ip),y
    iny
    tax                     ; flags from the opcode
    bmi @draw
    cmp #$40
    bcs @draw
    cmp #$1B
    bcs op_kill             ; unknown opcode: stop this thread
    lda optab_hi,x
    pha
    lda optab_lo,x
    pha
    rts
@draw:
    jmp op_draw
vm_carry:
    inc ip+1
vm_chk:                     ; keep ip below $A000; $A000 holds the next bank
    lda ip+1
    cmp #$A0
    bcc vm_op
    sbc #$20
    sta ip+1
    inc code_cur
    jsr map_code_banks
    jmp vm_op

op_jmp:                     ; Y = the target's high byte
    lda (ip),y
    tax
    iny
    lda (ip),y
    sta ip
    txa
    tay
    jmp vm_page
vm_goto:                    ; A = pc low, Y = high
    sta ip
vm_page:
    tya
    lsr a
    lsr a
    lsr a
    lsr a
    lsr a
    clc
    adc code_base
    cmp code_cur            ; the banks of code_cur are mapped between
    beq @same               ; instructions
    sta code_cur
    jsr map_code_banks      ; keeps Y
@same:
    tya
    and #$1F
    ora #$80
    sta ip+1
    bne vm_op

op_kill:
    ldx thread
    lda #$FF
    sta th_pc_lo,x
    sta th_pc_hi,x
    rts

op_yield:
    inc ip
    bne @s
    inc ip+1
@s:
    jsr get_pc
    ldx thread
    lda tmp0
    sta th_pc_lo,x
    lda tmp1
    sta th_pc_hi,x
    rts

op_cold:                    ; X = opcode
    inc ip
    bne @c
    inc ip+1
@c:
    lda cold_lo-$0A,x
    sta vecjmp
    lda cold_hi-$0A,x
    sta vecjmp+1
    jsr @go
    jmp vm_chk
@go:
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

; opcode -> handler - 1 (reached by rts)
optab_lo:
    .byte <(op_movconst-1), <(op_mov-1), <(op_add-1), <(op_addconst-1), <(op_call-1), <(op_ret-1), <(op_yield-1)
    .byte <(op_jmp-1), <(op_install-1), <(op_jnz-1), <(op_condjmp-1), <(op_cold-1), <(op_cold-1), <(op_cold-1)
    .byte <(op_cold-1), <(op_cold-1), <(op_cold-1), <(op_kill-1), <(op_cold-1), <(op_sub-1), <(op_and-1)
    .byte <(op_or-1), <(op_cold-1), <(op_cold-1), <(op_cold-1), <(op_cold-1), <(op_cold-1)
optab_hi:
    .byte >(op_movconst-1), >(op_mov-1), >(op_add-1), >(op_addconst-1), >(op_call-1), >(op_ret-1), >(op_yield-1)
    .byte >(op_jmp-1), >(op_install-1), >(op_jnz-1), >(op_condjmp-1), >(op_cold-1), >(op_cold-1), >(op_cold-1)
    .byte >(op_cold-1), >(op_cold-1), >(op_cold-1), >(op_kill-1), >(op_cold-1), >(op_sub-1), >(op_and-1)
    .byte >(op_or-1), >(op_cold-1), >(op_cold-1), >(op_cold-1), >(op_cold-1), >(op_cold-1)
; opcodes $0A.. that are subroutines
cold_lo:
    .byte <0, <op_setpal, <op_tasks, <op_selpage, <op_fillpage, <op_copypage, <op_display
    .byte <0, <op_string, <0, <0, <0, <op_shl, <op_shr
    .byte <op_sound, <op_resource, <op_music
cold_hi:
    .byte >0, >op_setpal, >op_tasks, >op_selpage, >op_fillpage, >op_copypage, >op_display
    .byte >0, >op_string, >0, >0, >0, >op_shl, >op_shr
    .byte >op_sound, >op_resource, >op_music

op_movconst:
    lda (ip),y
    tax
    iny
    lda (ip),y
    sta var_hi,x
    iny
    lda (ip),y
    sta var_lo,x
    iny
    jmp vm_next

op_mov:
    lda (ip),y
    tax
    iny
    lda (ip),y
    tay
    lda var_lo,y
    sta var_lo,x
    lda var_hi,y
    sta var_hi,x
    ldy #3
    jmp vm_next

op_add:
    lda (ip),y
    tax
    iny
    lda (ip),y
    tay
    clc
    lda var_lo,x
    adc var_lo,y
    sta var_lo,x
    lda var_hi,x
    adc var_hi,y
    sta var_hi,x
    ldy #3
    jmp vm_next

op_sub:
    lda (ip),y
    tax
    iny
    lda (ip),y
    tay
    sec
    lda var_lo,x
    sbc var_lo,y
    sta var_lo,x
    lda var_hi,x
    sbc var_hi,y
    sta var_hi,x
    ldy #3
    jmp vm_next

op_addconst:
    lda (ip),y
    tax
    iny
    iny                     ; low byte first
    lda (ip),y
    sta tmp0
    dey
    clc
    lda var_lo,x
    adc tmp0
    sta var_lo,x
    lda var_hi,x
    adc (ip),y
    sta var_hi,x
    ldy #4
    jmp vm_next

op_and:
    lda (ip),y
    tax
    iny
    iny                     ; low byte first
    lda (ip),y
    sta tmp0
    dey
    lda var_lo,x
    and tmp0
    sta var_lo,x
    lda var_hi,x
    and (ip),y
    sta var_hi,x
    ldy #4
    jmp vm_next

op_or:
    lda (ip),y
    tax
    iny
    iny                     ; low byte first
    lda (ip),y
    sta tmp0
    dey
    lda var_lo,x
    ora tmp0
    sta var_lo,x
    lda var_hi,x
    ora (ip),y
    sta var_hi,x
    ldy #4
    jmp vm_next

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
    lda (ip),y
    pha
    iny
    lda (ip),y
    pha
    lda ip                  ; the return address follows
    clc
    adc #3
    sta ip
    bcc @n
    inc ip+1
@n:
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
    tax
    pla
    tay
    txa
    jmp vm_goto
@over:
    pla
    pla
    jmp op_kill

op_ret:
    ldx csp
    beq @under
    dex
    stx csp
    lda cs_lo,x
    ldy cs_hi,x
    jmp vm_goto
@under:
    jmp op_kill

op_install:
    lda (ip),y
    and #63
    tax
    iny
    lda (ip),y
    sta th_rq_hi,x
    iny
    lda (ip),y
    sta th_rq_lo,x
    iny
    sty rq_any              ; any non-zero value
    jmp vm_next

op_jnz:                     ; --var; jump if not zero
    lda (ip),y
    tax
    iny
    lda var_lo,x
    bne @d
    dec var_hi,x
@d:
    dec var_lo,x
    lda var_lo,x
    ora var_hi,x
    beq @no
    jmp op_jmp
@no:
    ldy #4
    jmp vm_next

op_condjmp:
    lda (ip),y
    sta tmp4                ; condition
    iny
    lda (ip),y
    tax                     ; b = var X
    iny
    lda tmp4
    bmi @var
    asl a
    bmi @imm16
    lda (ip),y              ; a = unsigned byte
    sta tmp0
    lda #0
    beq @hi
@var:
    lda (ip),y
    sty tmp5
    tay
    lda var_lo,y
    sta tmp0
    lda var_hi,y
    ldy tmp5
    bne @hi
@imm16:
    lda (ip),y
    sta tmp1
    iny
    lda (ip),y
    sta tmp0
    lda tmp1
@hi:
    sta tmp1
    iny                     ; Y = the target
    ; signed compare b with a (tmp0/1): 1 equal, 2 b<a, 4 b>a
    lda var_lo,x
    cmp tmp0
    bne @ne
    lda var_hi,x
    cmp tmp1
    bne @ne
    lda #1
    bne @have
@ne:
    lda var_lo,x
    cmp tmp0
    lda var_hi,x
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
    iny
    iny
    jmp vm_next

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
    jmp map_code_banks      ; (an instruction may run on into the next bank)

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
    jsr color_planes_ext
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
    sta pscroll,x
    rts

op_copypage:
    jsr fetchb
    sta tmp6
    jsr fetchb
    jsr resolve_page
    sta tmp7                ; destination
    lda tmp6
    cmp #$FE
    bcc @chk_bit7
    jmp @plain
@chk_bit7:
    and #$BF
    sta tmp6
    and #$80
    bne @is_scroll
    jmp @plain
@is_scroll:
    lda tmp6
    and #3
    sta tmp6
    ; scrolled copy: check VAR_SCROLL_Y in -199..199 and scale to NES lines
    lda var_lo+VAR_SCROLL_Y
    sta tmp0
    lda var_hi+VAR_SCROLL_Y
    sta tmp1
    bmi @sc_neg
    bne @sc_rts             ; >= 256: out of range (no-op)
    lda tmp0
    cmp #200
    bcs @sc_rts
    bcc @sc_ok
@sc_neg:
    cmp #$FF
    bne @sc_rts
    lda tmp0
    cmp #<(-199)
    bcs @sc_ok
@sc_rts:
    rts
@sc_ok:
    jsr scale_y
    lda tmp0
    bne @sc_nz
    lda tmp6
    jmp @plain_res          ; dy == 0 NES lines: identical to a plain deferred copy!
@sc_nz:
    sta tmp5                ; signed NES-line dy (!= 0)
    lda tmp7
    beq @sc_eager           ; destination page 0: run eagerly
    cmp tmp6
    beq @sc_rts
    ldx tmp6
    beq @sc_from0           ; scrolling from page 0 -> defer as copy(0) + pscroll
    cpx front
    beq @sc_disp
    cpx back
    beq @sc_disp
    jsr save67              ; a kept picture: draw it once, then the same
    lda tmp5
    pha
    lda tmp6
    jsr materialize
    pla
    sta tmp5
    jsr load67
    pla
    pla
    jmp @sc_from0
@sc_disp:
    lda pscroll,x
    bne @sc_eager           ; source already has a deferred scroll: run eagerly
    lda pkind,x
    ora pend_lo,x
    ora pend_hi,x
    beq @sc_eager           ; source already materialized: run eagerly
    lda pkind,x
    cmp #2
    bcc @sc_clone
    lda pfa,x
    cmp tmp7
    beq @sc_eager           ; circular dependency: run eagerly
@sc_clone:
    jsr clone_deferred
    ldx tmp7
    lda tmp5
    sta pscroll,x
    rts
@sc_from0:
    jsr copy_sub
    ldx tmp7
    lda #2
    sta pkind,x
    lda tmp6
    sta pfa,x
    lda #0
    sta pend_lo,x
    sta pend_hi,x
    lda tmp5
    sta pscroll,x
    rts
@sc_eager:
    ; fallback: materialize both and run scrolled copy now (preserve scaled dy in tmp5)
    lda tmp5
    pha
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
    pla
    sta tmp5
    jsr copy_sub
    jmp copy_page_scroll
@plain:
    lda tmp6
    jsr resolve_page
    sta tmp6
@plain_res:
    cmp tmp7
    beq @r
    ldx tmp7
    beq @pl_p0              ; dest is page 0
    ldx tmp6
    beq @pl_lazy            ; src is page 0 (never deferred)
    lda pkind,x
    ora pend_lo,x
    ora pend_hi,x
    ora pscroll,x
    beq @pl_lazy            ; src already materialized: plain lazy copy
    lda pkind,x
    cmp #2
    bcc @pl_clone
    lda pfa,x
    cmp tmp7
    beq @pl_mat             ; circular: materialize src first
@pl_clone:
    cpx front               ; a page never on display (X = source) holds a
    beq @pl_cl              ; picture copied from again and again: draw it
    cpx back                ; once, rather than its records on every copy
    bne @pl_mat
@pl_cl:
    jmp clone_deferred
@pl_mat:
    jsr save67
    lda tmp6
    jsr materialize         ; the source as it stands now
    jsr load67
    pla
    pla
@pl_lazy:
    jsr copy_sub
    ldx tmp7
    lda #2
    sta pkind,x
    lda tmp6
    sta pfa,x
    lda #0
    sta pend_lo,x
    sta pend_hi,x
    sta pscroll,x
@r:
    rts
@pl_p0:
    jsr save67
    lda tmp6
    jsr materialize
    jsr load67
    jsr page0_write
    jsr load67
    pla
    pla
    jsr copy_sub
    jmp copy_page

; Clone deferred page tmp6 -> tmp7 (1..3, tmp6 != tmp7): copies pkind/pfa/pscroll/pend
; and pending draw records at $7000..$7000+pend without materializing! Keeps tmp5/tmp6/tmp7.
clone_deferred:
    jsr copy_sub
    ldx tmp6
    ldy tmp7
    lda pkind,x
    sta pkind,y
    lda pfa,x
    sta pfa,y
    lda pscroll,x
    sta pscroll,y
    lda pend_lo,x
    sta pend_lo,y
    sta tmp0
    lda pend_hi,x
    sta pend_hi,y
    sta tmp1
    ora tmp0
    beq @cd_r
    lda tmp6
    sta sh6
    sta MMC5_BANK6
    lda tmp7
    sta sh8
    sta MMC5_BANK8
    lda #0
    sta ptr0
    sta ptr1
    lda #$70
    sta ptr0+1
    lda #$90
    sta ptr1+1
    ldx tmp1
    beq @cd_tail
    ldy #0
@cd_pg:
    lda (ptr0),y
    sta (ptr1),y
    iny
    bne @cd_pg
    inc ptr0+1
    inc ptr1+1
    dex
    bne @cd_pg
@cd_tail:
    ldy tmp0
    beq @cd_done
    dey
@cd_tl:
    lda (ptr0),y
    sta (ptr1),y
    dey
    cpy #$FF
    bne @cd_tl
@cd_done:
    jsr map_code_banks
    jmp map_work
@cd_r:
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
    lda #<util_display_pace
    sta vecjmp
    lda #>util_display_pace
    sta vecjmp+1
    jsr call_util
    bcs @shownow
    rts
@shownow:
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
    lda #<util_display_prep
    sta vecjmp
    lda #>util_display_prep
    sta vecjmp+1
    jmp call_util

; ================================================================ deferred pages
; Draws onto pages 1-3 are kept as 10-byte records at $7000 in the page's own
; bank and only drawn when the page is shown or copied from. A fill or a copy
; onto such a page drops whatever was waiting there, so a frame that is never
; shown costs no drawing at all. Page 0 (backdrops, and the source of
; copy-from-page-0 fills) is always drawn at once; before it changes, every
; page with records waiting is drawn, since those may read it.
;   record: +0 segment bank (0 = text), shape: +1/+2 offset, +3/+4 x,
;   +5/+6 y, +7/+8 zoom;  text: +1/+2 string id, +3 x, +4 y, +5 colour

; stage holds a record: keep it for later, or draw it now onto page 0
draw_lazy:
    ldx work_page
    beq @now
    lda pscroll,x           ; pending post-draw scroll: flush before drawing on top
    bne @flush
    lda pend_hi,x           ; records full: draw them first
    cmp #$0F
    bcc @add
@flush:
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
    lda xrec+1
    sta tmp0
    lda xrec+2
    sta tmp1
    lda #0                  ; any tile column, unless a baked shape knows better
    sta draw_tl
    lda #TILES_W-1
    sta draw_tr
    lda xrec
    beq @text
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
    lda tmp0
    sta m1
    lda tmp1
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
    jmp draw_mark

; A = page: draw its deferred fill or copy and its records, now
materialize:
    tax
    lda pkind,x
    ora pend_lo,x
    ora pend_hi,x
    ora pscroll,x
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
    jsr color_planes_ext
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
    beq @post_scroll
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
@post_scroll:
    ldx mat_p
    lda pscroll,x
    beq @done
    sta tmp5
    lda #0
    sta pscroll,x
    lda #<util_scroll_inplace
    sta vecjmp
    lda #>util_scroll_inplace
    sta vecjmp+1
    jsr call_util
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
    pla                     ; end this thread (not back to op_cold)
    pla
    jmp op_kill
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
; X = opcode ($40 up), Y = 1
op_draw:
    stx opcode
    lda #64
    sta stage+7
    lda #0
    sta stage+4
    sta stage+6
    sta stage+8
    lda cin_base
    sta stage
    txa
    bpl op_draw_sprite
    lda (ip),y              ; offset = ((op << 8) | b) << 1
    asl a
    sta stage+1
    lda opcode
    rol a
    sta stage+2
    iny
    lda (ip),y
    sta stage+3
    iny
    lda (ip),y
    iny
    cmp #200                ; y > 199: y = 199, x += y - 199
    bcc @y
    sbc #199
    clc
    adc stage+3
    sta stage+3
    lda #199
    bcc @y
    inc stage+4
@y:
    sta stage+5
op_draw_go:                 ; Y = length: past the instruction, then draw
    tya
    clc
    adc ip
    sta ip
    bcc @d
    inc ip+1
@d:
    jsr draw_lazy
    jmp vm_chk

op_draw_sprite:
    iny                     ; offset << 1
    lda (ip),y
    asl a
    sta stage+1
    dey
    lda (ip),y
    rol a
    sta stage+2
    iny
    iny
    lda (ip),y              ; x: 16-bit, a variable, a byte, or a byte + $100
    iny
    sta stage+3
    lda opcode
    and #$30
    beq @x16
    cmp #$20
    beq @y
    bcs @x9
    ldx stage+3
    lda var_lo,x
    sta stage+3
    lda var_hi,x
    sta stage+4
    jmp @y
@x16:
    lda stage+3
    sta stage+4
    lda (ip),y
    iny
    sta stage+3
    jmp @y
@x9:
    inc stage+4
@y:
    lda (ip),y              ; y: 16-bit, a variable, or a byte
    iny
    sta stage+5
    lda opcode
    and #$0C
    beq @y16
    cmp #$04
    bne @z
    ldx stage+5
    lda var_lo,x
    sta stage+5
    lda var_hi,x
    sta stage+6
    jmp @z
@y16:
    lda stage+5
    sta stage+6
    lda (ip),y
    iny
    sta stage+5
@z:
    lda opcode              ; zoom: 1, a variable, a byte, or 1 from segment 2
    and #$03
    beq @go
    cmp #$02
    beq @z8
    bcs @seg2
    lda (ip),y
    iny
    tax
    lda var_lo,x
    sta stage+7
    lda var_hi,x
    sta stage+8
@go:
    jmp op_draw_go
@z8:
    lda (ip),y
    iny
    sta stage+7
    jmp op_draw_go
@seg2:
    lda vid2_base
    sta stage
    jmp op_draw_go

; A = first bank of the segment, tmp0/tmp1 = offset; draw shape at ptx/pty
draw_at:
    sta pseg
    jsr seek_poly
    lda #$FF
    sta color
    jsr draw_shape
draw_mark:
    lda #ROM|UTIL_BANK      ; util_mark_dirty runs at $A000 (+UTIL_A)
    sta shA
    sta MMC5_BANKA
    jsr util_mark_dirty+UTIL_A
    jmp map_code_banks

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
    bne @mul8
    lda #0
    sta tmp1
    rts
@mul8:                      ; fast 8x8 MMC5 hardware multiply: (A * zoom) >> 6
    sta $5206               ; zoom (0..255)
    lda tmp0
    sta $5205               ; byte (0..255)
    lda $5205               ; lo
    sta prod
    lda $5206               ; hi
    sta tmp0
    lda #0
    sta tmp1
    asl prod
    rol tmp0
    rol tmp1
    asl prod
    rol tmp0
    rol tmp1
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
    tax                     ; else a link to a baked shape
    lda #ROM|EXT_BANK       ; (draw_at maps the code banks again)
    sta sh8
    sta MMC5_BANK8
    jmp bk_draw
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
.if CULL_W > 0
    ; perf experiment: drop tiny polygons (bbw + bbh <= CULL_W in 320x200 units)
    lda bbw+1
    bne @nocull
    lda bbw
    clc
    adc bbh
    bcs @nocull
    cmp #CULL_W+1
    bcc @culled
@nocull:
.endif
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
@culled:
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
    lda #ROM|UTIL_BANK      ; color_planes & rasteriser tables at $A000 while drawing
    sta shA
    sta MMC5_BANKA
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
    jmp @poly_done          ; copying page 0 onto itself does nothing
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
    bne @poly_done
    lda ptx
    ror a
    sta sx1
    sta sx2
    cmp #SCR_W
    bcs @poly_done
    lda pty
    sta tmp0
    lda pty+1
    sta tmp1
    jsr scale_y
    lda tmp1
    bne @poly_done
    lda tmp0
    cmp #SCR_H
    bcs @poly_done
    sta spy
    jsr span
    jmp @poly_done
@strip:
    jsr quad_strip
@poly_done:
    lda pbank
    ora #ROM
    sta shA
    sta MMC5_BANKA
    rts

; colour index (0-15) -> c0/c1 plane bytes from the part's LUT (util bank at $A000)
color_planes:
    and #$0F
    cmp cp_key
    bne @new
    lda ce0
    sta c0
    lda ce1
    sta c1
    rts
@new:
    jmp util_color_planes+UTIL_A

; same as color_planes, callable when util bank is not mapped at $A000
color_planes_ext:
    and #$0F
    cmp cp_key
    bne @new
    lda ce0
    sta c0
    lda ce1
    sta c1
    rts
@new:
    sta tmp2
    lda #<util_color_planes_t2
    sta vecjmp
    lda #>util_color_planes_t2
    sta vecjmp+1
    jmp call_util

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
    bpl quad_slice
    lda vy_lo,x
    sta yrow
    lda vy_hi,x
    sta yrow+1
quad_slice:
    lda nv
    sec
    sbc #2
    sta nv
    bne @go
    jmp quad_done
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
    jmp quad_nexts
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
    jmp quad_nexts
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
    jsr edge_step+UTIL_A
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
    jsr edge_step+UTIL_A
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
    jmp quad_nexts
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
    ; hoist dmin/dmax update: once per slice instead of once per scanline
    lda spy
    cmp dmin
    bcs @dm1
    sta dmin
@dm1:
    clc
    adc rcnt
    sbc #0                  ; carry clear: A = spy + rcnt - 1
    cmp dmax
    bcc @dm2
    sta dmax
@dm2:
    ; Fast Path 1: vertical edges (sl == 0 && sr == 0) — constant sx1/sx2 for slice
    lda sl
    ora sl+1
    ora sl+2
    ora sr
    ora sr+1
    ora sr+2
    bne @not_rect
    jmp slice_rect
@not_rect:
    ; Fast Path 2: on-screen non-crossing trapezoid (rcnt >= 3)
    lda rcnt
    cmp #3
    bcc @line
    jsr check_onscr+UTIL_A
    bcc @line
    lda mode
    bne @onscr_gen
    lda c_fast
    bmi @onscr_gen
@onscr_fast:
    lda xl+1
    sta sx1
    lda xr+1
    sta sx2
    jsr span_solid_fast
    clc
    lda xl
    adc sl
    sta xl
    lda xl+1
    adc sl+1
    sta xl+1
    clc
    lda xr
    adc sr
    sta xr
    lda xr+1
    adc sr+1
    sta xr+1
    inc spy
    dec rcnt
    bne @onscr_fast
    jmp quad_slice_end
@onscr_gen:
    lda xl+1
    sta sx1
    lda xr+1
    sta sx2
    jsr span_nomark
    clc
    lda xl
    adc sl
    sta xl
    lda xl+1
    adc sl+1
    sta xl+1
    clc
    lda xr
    adc sr
    sta xr
    lda xr+1
    adc sr+1
    sta xr+1
    inc spy
    dec rcnt
    bne @onscr_gen
    jmp quad_slice_end
@line:
    jsr clip_edges
    bcc @lstep
    jsr span_nomark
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
quad_slice_end:
    lda hh                  ; rows left: the slice runs off the bottom
    ora hh+1
    bne quad_done
quad_nexts:
    inc qi
    dec qj
    jmp quad_slice
quad_done:
    rts

; Order and clip xl/xr to [0, SCR_W-1] -> sx1/sx2, C=1 if visible.
clip_edges:
    lda xr+1
    cmp xl+1
    lda xr+2
    sbc xl+2
    bvc @o1
    eor #$80
@o1:
    bmi @sw
    lda xr+2
    bmi @off
    sta tmp3
    ldy xr+1
    ldx xl+1
    lda xl+2
    jmp @clip
@sw:
    lda xl+2
    bmi @off
    sta tmp3
    ldy xl+1
    ldx xr+1
    lda xr+2
@clip:
    beq @lok
    bpl @off
    ldx #0
    beq @lset
@lok:
    cpx #SCR_W
    bcs @off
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
    sec
    rts
@off:
    clc
    rts

; Axis-aligned vertical-edge slice (sl == 0 && sr == 0): clip once, skip per-line stepping.
slice_rect:
    jsr clip_edges
    bcc @slice_off
    lda mode
    bne @rect_gen
    lda c_fast
    bpl @rect_solid
@rect_gen:
    jsr span_nomark
    inc spy
    dec rcnt
    bne @rect_gen
@slice_off:
    jmp quad_slice_end
@rect_solid:
    ldx sx1
    lda lmask_x+UTIL_A,x
    sta lmask
    lda tile_x+UTIL_A,x
    sta tx1
    ldx sx2
    lda rmask_x+UTIL_A,x
    sta rmask
    lda tile_x+UTIL_A,x
    sta tx2
    ; mark dirty chunks once for all tile rows covered by [spy .. spy+rcnt-1]
    ldx tx1
    lda c_lo_x+UTIL_A,x
    ldx tx2
    and c_hi_x+UTIL_A,x
    sta tmp2                ; chunk bitmask for this rectangle
    lda spy
    clc
    adc rcnt
    sbc #0                  ; spy + rcnt - 1
    lsr a
    lsr a
    lsr a
    sta tmp3                ; rmax
    lda spy
    lsr a
    lsr a
    lsr a
    tax
@rdirty:
    lda rchunk,x
    ora tmp2
    sta rchunk,x
    cpx tmp3
    inx
    bcc @rdirty
    ; compute starting row pointer p0
    ldx spy
    lda row_lo,x
    sta p0
    lda row_hi,x
    sta p0+1
    lda tx1
    cmp tx2
    beq @rect_one
    jmp @rect_multi
@rect_one:
    ; 1-tile solid rectangle (uses p0 with Y=tx1 and Y=tx1+20 — no p1 needed!)
    lda lmask
    and rmask
    sta lmask               ; mask
    eor #$FF
    sta rmask               ; ~mask
    lda tx1
    clc
    adc #TILES_W
    sta p1                  ; tx1 + 20 (free in 1-tile rect; preserves tmp1..tmp7)
@r1_loop:
    lda spy
    and #3
    cmp #2
    bne @r1_np
    jsr rect_tpal
@r1_np:
    jsr solid_one_row
@r1_adv:
    lda p0
    clc
    adc #TILES_W*2
    sta p0
    bcc @r1_nc
    inc p0+1
@r1_nc:
    inc spy
    dec rcnt
    bne @r1_loop
    jmp quad_slice_end
@rect_multi:
    lda p0
    clc
    adc #TILES_W
    sta p1
    lda p0+1
    adc #0
    sta p1+1
    lda lmask
    eor #$FF
    sta s0                  ; ~lmask (s0/s1 free in solid mode; preserves tmp1..tmp7)
    lda rmask
    eor #$FF
    sta s1                  ; ~rmask
@rm_loop:
    lda spy
    and #3
    cmp #2
    bne @rm_np
    jsr rect_tpal
@rm_np:
    jsr solid_multi_row
    lda p0
    clc
    adc #TILES_W*2
    sta p0
    bcc @rm_c1
    inc p0+1
@rm_c1:
    lda p1
    clc
    adc #TILES_W*2
    sta p1
    bcc @rm_c2
    inc p1+1
@rm_c2:
    inc spy
    dec rcnt
    bne @rm_loop
    jmp quad_slice_end

rect_tpal:
    lda spy
    lsr a
    lsr a
    lsr a
    tax
    lda tile_row20,x
    sta tpp
    lda #>TILEPAL
    sta tpp+1
    jmp util_span_tpal+UTIL_A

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
; Updates dmin/dmax (used by fill_polygon point and util_draw_string).
span:
    ldx spy
    cpx dmin                ; drawn line range, for the page's dirty rows
    bcs @dm
    stx dmin
@dm:
    cpx dmax
    bcc @dm_ok
    stx dmax
@dm_ok:
; span_nomark: called by quad_strip, which already updated dmin/dmax for the slice.
span_nomark:
    lda mode
    bne @gen
    lda c_fast
    bmi @gen
    jmp span_solid_fast
@gen:
    ldx spy                 ; odd lines take the other half of a dithered colour
    lda mode
    bne @lr                 ; blend/copy never use c0/c1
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
    ; mark dirty 5-tile chunks for this row
    lda spy
    lsr a
    lsr a
    lsr a
    tay
    ldx tx1
    lda c_lo_x+UTIL_A,x
    ldx tx2
    and c_hi_x+UTIL_A,x
    ora rchunk,y
    sta rchunk,y
    ; tile palettes: lines 2 and 6 of each tile row
    lda txt_any
    bne @tline
    lda spy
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
    jsr util_span_tpal+UTIL_A
    jmp @nopal
@pcopy:
    ldy tx1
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
    jsr @edge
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
@edge:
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

; Fast solid non-dithered span (mode == 0, c_fast in 0..3 -> c0, c1 in {$00, $FF}).
; Skips dmin/dmax, odd/even parity, mode dispatch, and eor/and/eor completely.
; Unrolls 1-tile, 2-tile, and 3-tile spans (94%+ of all spans).
span_solid_fast:
    ldx spy
    lda row_lo,x
    sta p0
    lda row_hi,x
    sta p0+1
    ldx sx1
    lda tile_x+UTIL_A,x
    sta tx1
    ldy sx2
    lda tile_x+UTIL_A,y
    sta tx2
    cmp tx1
    beq @sf_one
    jmp sf_multi
@sf_one:
    ; 1-tile solid span (66%+ of spans) — uses p0 with Y=tx1 and Y=tx1+20 (no p1!)
    lda lmask_x+UTIL_A,x
    and rmask_x+UTIL_A,y
    sta lmask
    eor #$FF
    sta rmask
    lda tx1
    clc
    adc #TILES_W
    sta p1                  ; tx1 + 20 (p1 unused in 1-tile mode; preserves tmp1..tmp7)
    lda spy
    lsr a
    lsr a
    lsr a
    tay
    ldx tx1
    lda c_bit_x+UTIL_A,x
    ora rchunk,y
    sta rchunk,y
    lda txt_any
    bne @sf1_tp
    lda spy
    and #3
    cmp #2
    bne solid_one_row
@sf1_tp:
    lda tile_row20,y
    sta tpp
    lda #>TILEPAL
    sta tpp+1
    jsr util_span_tpal+UTIL_A
; 1-tile solid non-dithered write: p0, lmask=mask, rmask=~mask, tx1, p1=tx1+20, c_fast (0..3)
solid_one_row:
    ldx c_fast
    beq @sf1_c0
    dex
    beq @sf1_c1
    dex
    beq @sf1_c2
    ldy tx1
    lda lmask
    ora (p0),y
    sta (p0),y
    ldy p1
    lda lmask
    ora (p0),y
    sta (p0),y
    rts
@sf1_c0:
    ldy tx1
    lda rmask
    and (p0),y
    sta (p0),y
    ldy p1
    lda rmask
    and (p0),y
    sta (p0),y
    rts
@sf1_c1:
    ldy tx1
    lda lmask
    ora (p0),y
    sta (p0),y
    ldy p1
    lda rmask
    and (p0),y
    sta (p0),y
    rts
@sf1_c2:
    ldy tx1
    lda rmask
    and (p0),y
    sta (p0),y
    ldy p1
    lda lmask
    ora (p0),y
    sta (p0),y
    rts
sf_multi:
    lda lmask_x+UTIL_A,x
    sta lmask
    lda rmask_x+UTIL_A,y
    sta rmask
    lda p0
    clc
    adc #TILES_W
    sta p1
    lda p0+1
    adc #0
    sta p1+1
    lda spy
    lsr a
    lsr a
    lsr a
    tay
    ldx tx1
    lda c_lo_x+UTIL_A,x
    ldx tx2
    and c_hi_x+UTIL_A,x
    ora rchunk,y
    sta rchunk,y
    lda txt_any
    bne @sfm_tp
    lda spy
    and #3
    cmp #2
    bne @sfm_np
@sfm_tp:
    lda tile_row20,y
    sta tpp
    lda #>TILEPAL
    sta tpp+1
    jsr util_span_tpal+UTIL_A
@sfm_np:
    lda lmask
    eor #$FF
    sta s0                  ; ~lmask (s0/s1 free in solid mode; preserves tmp1..tmp7)
    lda rmask
    eor #$FF
    sta s1                  ; ~rmask
; Draws a multi-tile solid non-dithered span (tx1 < tx2) using p0/p1, lmask/rmask,
; s0=~lmask, s1=~rmask, c_fast (0..3), c0/c1. Unrolls 2-tile and 3-tile spans.
solid_multi_row:
    ldy tx1
    ldx c_fast
    bne @sm_nz
    jmp @sm_c0
@sm_nz:
    dex
    beq @sm_c1
    dex
    bne @sm_c3
    jmp @sm_c2
@sm_c3:
    ; c_fast == 3 ($FF, $FF)
    lda lmask
    ora (p0),y
    sta (p0),y
    lda lmask
    ora (p1),y
    sta (p1),y
    iny
    cpy tx2
    beq @sm3_r
    lda #$FF
@sm3_m:
    sta (p0),y
    sta (p1),y
    iny
    cpy tx2
    bne @sm3_m
@sm3_r:
    lda rmask
    ora (p0),y
    sta (p0),y
    lda rmask
    ora (p1),y
    sta (p1),y
    rts
@sm_c0:
    ; c_fast == 0 ($00, $00)
    lda s0
    and (p0),y
    sta (p0),y
    lda s0
    and (p1),y
    sta (p1),y
    iny
    cpy tx2
    beq @sm0_r
    lda #0
@sm0_m:
    sta (p0),y
    sta (p1),y
    iny
    cpy tx2
    bne @sm0_m
@sm0_r:
    lda s1
    and (p0),y
    sta (p0),y
    lda s1
    and (p1),y
    sta (p1),y
    rts
@sm_c1:
    ; c_fast == 1 ($FF, $00)
    lda lmask
    ora (p0),y
    sta (p0),y
    lda s0
    and (p1),y
    sta (p1),y
    iny
    cpy tx2
    beq @sm1_r
    lda #$FF
    ldx #0
@sm1_m:
    sta (p0),y
    txa
    sta (p1),y
    iny
    cpy tx2
    beq @sm1_r
    lda #$FF
    bne @sm1_m
@sm1_r:
    lda rmask
    ora (p0),y
    sta (p0),y
    lda s1
    and (p1),y
    sta (p1),y
    rts
@sm_c2:
    ; c_fast == 2 ($00, $FF)
    lda s0
    and (p0),y
    sta (p0),y
    lda lmask
    ora (p1),y
    sta (p1),y
    iny
    cpy tx2
    beq @sm2_r
    lda #0
    ldx #$FF
@sm2_m:
    sta (p0),y
    txa
    sta (p1),y
    iny
    cpy tx2
    beq @sm2_r
    lda #0
    beq @sm2_m
@sm2_r:
    lda s1
    and (p0),y
    sta (p0),y
    lda rmask
    ora (p1),y
    sta (p1),y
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
    cpy tx2
    beq @last
    lda #$FF
@mid:
    sta (p1),y
    iny
    cpy tx2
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
    lda #ROM|EXT_BANK       ; the unrolled fill lives in the extension bank
    sta sh8
    sta MMC5_BANK8
    jsr util_fill_fast
    jsr map_code_banks
    jmp map_work

; copy page tmp6 -> tmp7. If tmp7 still holds a copy of tmp6 (nothing has
; changed tmp6 since), only the dirty 5-tile chunks drawn on since are copied.
copy_page:
    lda tmp6
    cmp tmp7
    bne @do_cp
    rts
@do_cp:
    lda tmp7
    jsr invalidate          ; pages copied from tmp7 are stale now
    ldx tmp7
    lda pdsrc,x
    cmp tmp6
    bne @full
    ldy page_off6,x
    ldx #0
@cp_m:
    lda pdirty,y
    sta rchunk,x            ; scratch: copy_page never runs inside draw_at
    iny
    inx
    cpx #6
    bne @cp_m
    beq @go
@full:
    lda page_bit,x          ; whatever its extents say
    ora ext_bad
    sta ext_bad
    lda #$FF
    ldx #5
@cf_m:
    sta rchunk,x
    dex
    bpl @cf_m
@go:
    ; clear pdirty[tmp7] and record pdsrc[tmp7] = tmp6
    ldx tmp7
    lda tmp6
    sta pdsrc,x
    ldy page_off6,x
    lda #0
    ldx #5
@cp_z:
    sta pdirty,y
    iny
    dex
    bpl @cp_z
    ; touch matching halves' hchg with rchunk[0..5]
    lda tmp7
    cmp hsrc
    bne @th1
    ldy #5
@t0:
    lda hchg,y
    ora rchunk,y
    sta hchg,y
    dey
    bpl @t0
@th1:
    lda tmp7
    cmp hsrc+1
    bne @domap
    ldy #5
@t1:
    lda hchg+6,y
    ora rchunk,y
    sta hchg+6,y
    dey
    bpl @t1
@domap:
    lda tmp6
    sta sh6
    sta MMC5_BANK6
    lda tmp7
    sta sh8
    sta MMC5_BANK8
    jsr copy_rows
    ldx tmp7                ; its extents count again
    lda page_bit,x
    eor #$FF
    and ext_bad
    sta ext_bad
    jsr map_code_banks
    jmp map_work
@r:
    rts

; copy the 5-tile chunks set in packed rchunk[0..5] using upload3.bin copy_row_0..11
copy_rows:
    lda shA
    pha
    lda #ROM|UPLOAD_BANK+3
    sta shA
    sta MMC5_BANKA
    lda #0
    sta tmp2                ; packed byte index (0..5)
@byte:
    ldx tmp2
    lda rchunk,x
    beq @nextb
    sta tmp3
    lda #0
    sta rchunk,x            ; leave rchunk zeroed
    ; even row: r = tmp2 * 2, mask = tmp3 & $0F
    lda tmp3
    and #$0F
    beq @odd
    sta tmp4
    lda tmp2
    asl a
    jsr copy_row_mask
@odd:
    ; odd row: r = tmp2 * 2 + 1, mask = tmp3 >> 4
    lda tmp3
    lsr a
    lsr a
    lsr a
    lsr a
    beq @nextb
    sta tmp4
    lda tmp2
    asl a
    ora #1
    jsr copy_row_mask
@nextb:
    inc tmp2
    lda tmp2
    cmp #6
    bne @byte
    pla
    sta shA
    sta MMC5_BANKA
    rts

; A = row (0..11), tmp4 = 4-bit chunk mask (1..15): copy the marked chunks'
; columns, no further than the row's extents, which start afresh
copy_row_mask:
    tay
    lsr a                   ; C = row & 1, A = row >> 1
    tax
    lda #$00
    bcc @lo
    lda #$80
@lo:
    sta cjmp
    txa
    clc
    adc #>(UPLOAD_ORG+$0800)
    sta cjmp+1
    lda ROW_MIN+$2000,y     ; (the page copied onto is at $8000)
    sta tmp0
    lda ROW_MAX+$2000,y
    sta tmp1
    lda #$FF
    sta ROW_MIN+$2000,y
    lda #0
    sta ROW_MAX+$2000,y
    ldx tmp7
    lda ext_bad
    and page_bit,x
    beq @ext
    lda #0
    sta tmp0
    lda #TILES_W-1
    sta tmp1
@ext:
    ldx tmp4
    lda cspan_1,x
    jsr @run
    ldx tmp4
    lda cspan_2,x
    beq @done
@run:
    pha
    lsr a
    lsr a
    tax
    lda cspan_col,x
    sta tmp5                ; first column
    pla
    and #$03
    tay
    lda cspan_cnt,y
    clc
    adc tmp5                ; last column
    cmp tmp1
    bcc @c1
    lda tmp1
@c1:
    ldx tmp5
    cpx tmp0
    bcs @c2
    ldx tmp0
@c2:
    stx tmp5
    sec
    sbc tmp5
    bcc @done               ; nothing between
    tay
    jmp (cjmp)
@done:
    rts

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

; copy page tmp6 -> tmp7 shifted down by signed NES-line tmp5 (validated & scaled)
copy_page_scroll:
    lda tmp6
    cmp tmp7
    beq @r
    lda tmp5
    pha
    jsr copy_page
    pla
    sta tmp5
    lda tmp7
    sta sh6
    sta MMC5_BANK6
    lda #<util_scroll_inplace
    sta vecjmp
    lda #>util_scroll_inplace
    sta vecjmp+1
    jsr call_util
    jmp map_work
@r:
    rts

.include "gen/fastpage.inc"

; ================================================================ tables
.segment "RODATA"
tile_row20: .byte 0, 20, 40, 60, 80, 100, 120, 140, 160, 180, 200, 220
page_off6:  .byte 0, 6, 12, 18
page_bit:   .byte 1, 2, 4, 8
; packed (start_chunk << 2) | (chunk_cnt - 1); cspan_2 == 0 means no second run
cspan_col:  .byte 0, 5, 10, 15
cspan_cnt:  .byte 4, 9, 14, 19
cspan_1:    .byte $00,$00,$04,$01,$08,$00,$05,$02,$0C,$00,$04,$01,$09,$00,$06,$03
cspan_2:    .byte $00,$00,$00,$00,$00,$08,$00,$00,$00,$0C,$0C,$0C,$00,$09,$00,$00
.include "gen/tables.inc"

.segment "VECTORS"
    .word nmi, reset, irq
