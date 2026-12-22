; awnes runtime: the shadow filter, in the last upload bank after the chunk
; copiers and comparers buildruntime generates (runs at $A000 + $1A00).
; Original code; ships with no game data.
;
; PRG-RAM banks 4 and 5 shadow the two pattern table halves, so chunks that
; would be sent unchanged can be left out. A chunk sent without its shadow
; being kept up is marked in sh_stale and never compared until it is again.
.segment "UP3CODE"

; X = half (0/1), its shadow at $C000, the page to send at $6000.
; Clears the chunks of up_chunks that need no sending; tmp3 = 0 if none does.
up3_filter:
    lda up3_base,x
    sta tmp6
    ; tmp7 = chunks marked and not looked at yet, tmp3 = chunks to send so far
    lda #0
    sta tmp7
    sta tmp3
    sta tmp0                ; tile row
    ldx #5
@cnt:
    lda up_chunks,x
    pha
    and #$0F
    tay
    lda up3_pop,y
    clc
    adc tmp7
    sta tmp7
    pla
    lsr a
    lsr a
    lsr a
    lsr a
    tay
    lda up3_pop,y
    clc
    adc tmp7
    sta tmp7
    dex
    bpl @cnt
@row:
    lda tmp0
    lsr a
    tax                     ; X = byte of up_chunks
    lda #$01
    bcc @even
    lda #$10
@even:
    sta tmp4                ; the chunk's bit
    lda #0
    sta tmp5                ; its first tile column
@chunk:
    lda up_chunks,x
    and tmp4
    beq @next
    ; the rest fits one upload pass: send it all, comparing gains nothing
    lda tmp3
    clc
    adc tmp7
    cmp #UP_NOCMP+1
    bcc @enough
    dec tmp7
    txa
    clc
    adc tmp6
    tay
    lda sh_stale,y
    and tmp4
    beq @cmp
    eor sh_stale,y
    sta sh_stale,y
    lda #DIFF_COPY          ; not comparable: bring its shadow up to date
    bne @do
@cmp:
    lda #0
@do:
    sta cjmp
    lda tmp0
    clc
    adc #DIFF_PAGE
    sta cjmp+1
    ldx tmp5
    ldy #4
    jsr @go                 ; C = 1: it differs (and the shadow has it now)
    php
    lda tmp0
    lsr a
    tax
    plp
    bcc @same
    inc tmp3
    bne @next
@same:
    lda tmp4
    eor #$FF
    and up_chunks,x
    sta up_chunks,x
@next:
    asl tmp4
    lda tmp5
    clc
    adc #5
    sta tmp5
    cmp #20
    bcc @chunk
    inc tmp0
    lda tmp0
    cmp #12
    bcc @row
    rts
@go:
    jmp (cjmp)
@enough:                    ; this chunk and all after it go stale
    lda tmp3
    ora #1
    sta tmp3
    txa
    clc
    adc tmp6
    tay
    lda #0
    sec
    sbc tmp4                ; this bit and up
    and up_chunks,x
    jmp @st
@stl:
    lda up_chunks,x
@st:
    ora sh_stale,y
    sta sh_stale,y
    iny
    inx
    cpx #6
    bcc @stl
    rts

up3_base: .byte 0, 6
up3_pop:  .byte 0, 1, 1, 2, 1, 2, 2, 3, 1, 2, 2, 3, 2, 3, 3, 4
