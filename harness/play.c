/* Playthrough runner: agnes (MIT, see LICENSE.agnes) runs the ROM and plays a
 * recorded input stream in the DOS demo's DEMO3.JOY format through part PART:
 * one input mask per VM tick, given to the runtime's read_input just as the
 * original engine feeds the file, a tick ahead (read_input runs at the end of
 * a tick and sets the input for the next one). The pad itself is held at the
 * same buttons, so an NMI inside read_input reads the same.
 *
 *   play ROM FRAMES OUTDIR JOYFILE SHOTEVERY JOY READ_INPUT CUR_PART VMFRAMES FRAMES_VAR [PART
 *        [HOLD_FROM HOLD_FRAMES]...]
 * addresses in hex (from runtime/runtime.lbl); PART defaults to 2 (16002).
 * Each HOLD_FROM HOLD_FRAMES pair holds Start on the pad from frame HOLD_FROM
 * for HOLD_FRAMES frames (hold Start to skip the intro), before the stream
 * starts.
 * JOYFILE "-" plays no input. Prints per second: second, part, frames shown,
 * VM ticks, ticks under the stream, stream position; then "end" with the
 * stream's last used byte.
 *
 * DEMO3.JOY: first byte pair (mask, count) holds for count ticks, every later
 * pair for count + 1; mask bits 1 right, 2 left, 4 down, 8 up, $80 action,
 * the same layout as the runtime's joy byte.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "agnes.c"

static void save_ppm(agnes_t *nes, const char *path) {
    FILE *f = fopen(path, "wb");
    fprintf(f, "P6\n256 240\n255\n");
    for (int y = 0; y < 240; y++)
        for (int x = 0; x < 256; x++) {
            agnes_color_t c = agnes_get_screen_pixel(nes, x, y);
            fputc(c.r, f); fputc(c.g, f); fputc(c.b, f);
        }
    fclose(f);
}

static uint8_t jb[65536];
static int jn, jpos, jcount, jmask;

static int joy_next(void) {
    if (jpos >= jn) return 0;
    if (jcount == 0) { jmask = jb[jpos++]; jcount = jpos < jn ? jb[jpos++] : 0; }
    else jcount--;
    return jmask;
}

int main(int argc, char **argv) {
    if (argc < 11) { fprintf(stderr, "usage: see play.c\n"); return 2; }
    FILE *f = fopen(argv[1], "rb");
    if (!f) { perror(argv[1]); return 1; }
    fseek(f, 0, SEEK_END); long n = ftell(f); fseek(f, 0, SEEK_SET);
    uint8_t *rom = malloc(n); fread(rom, 1, n, f); fclose(f);
    int frames = atoi(argv[2]);
    const char *out = argv[3];
    if (strcmp(argv[4], "-")) {
        if (!(f = fopen(argv[4], "rb"))) { perror(argv[4]); return 1; }
        jn = fread(jb, 1, sizeof jb, f); fclose(f);
    }
    int every = atoi(argv[5]);
    int a_joy = strtol(argv[6], 0, 16), a_ri = strtol(argv[7], 0, 16), a_part = strtol(argv[8], 0, 16);
    int a_vm = strtol(argv[9], 0, 16), a_fr = strtol(argv[10], 0, 16);
    int part = argc > 11 ? atoi(argv[11]) : 2;
    int nhold = argc > 12 ? (argc - 12) / 2 : 0;
    int last_used = 0;   /* stream position after the last non-zero mask */
    agnes_t *nes = agnes_make();
    if (!agnes_load_ines_data(nes, rom, n)) { fprintf(stderr, "load failed\n"); return 1; }
    agnes_input_t none = {0};
    agnes_set_input(nes, &none, NULL);
    int started = 0, ticks = 0, lf = 0, lv = 0, fed_vm = -1, jlast = 0;
    for (int fr = 1; fr <= frames; fr++) {
        bool nf = false;
        if (!started && nhold) {     /* Start held on the pad, or nothing */
            agnes_input_t in = {0};
            for (int h = 0; h < nhold; h++) {
                int from = atoi(argv[12 + 2 * h]), len = atoi(argv[13 + 2 * h]);
                if (fr >= from && fr < from + len) in.start = true;
            }
            agnes_set_input(nes, &in, NULL);
        }
        while (!nf) {
            int vmf = nes->ram[a_vm] | nes->ram[a_vm + 1] << 8;
            if (nes->cpu.pc == a_ri && nes->ram[a_part] == part && jn && started && vmf == fed_vm) {
                /* read_input again in the same tick: an NMI came in right at
                 * its first instruction and agnes stops there twice. Same
                 * input again, not the next one. */
                nes->ram[a_joy] = jlast;
            } else if (nes->cpu.pc == a_ri && nes->ram[a_part] == part && jn) {
                fed_vm = vmf;
                if (!started) {          /* the stream starts with the part */
                    started = 1;
                    jmask = jb[0]; jcount = jn > 1 ? jb[1] : 0; jpos = 2;
                    joy_next();          /* the tick just run had its input */
                }
                int j = jlast = joy_next();
                if (j) last_used = jpos;
                nes->ram[a_joy] = j;
                agnes_input_t in = { .right = j & 1, .left = j >> 1 & 1, .down = j >> 2 & 1,
                                     .up = j >> 3 & 1, .b = j >> 6 & 1, .a = j >> 7 & 1 };
                agnes_set_input(nes, &in, NULL);
                ticks++;
            } else if (started && nes->cpu.pc == a_ri && nes->ram[a_part] != part) {
                agnes_set_input(nes, &none, NULL);
            }
            if (!agnes_tick(nes, &nf)) { printf("CPU stopped at frame %d\n", fr); return 1; }
        }
        if (every && fr % every == 0) {
            char p[512]; snprintf(p, sizeof p, "%s/frame%05d.ppm", out, fr); save_ppm(nes, p);
        }
        if (fr % 60 == 0) {
            int fl = nes->ram[a_fr] | nes->ram[a_fr + 1] << 8, vm = nes->ram[a_vm] | nes->ram[a_vm + 1] << 8;
            printf("%d %d %d %d %d %d\n", fr / 60, 16000 + nes->ram[a_part], (fl - lf) & 0xFFFF,
                   (vm - lv) & 0xFFFF, ticks, jpos);
            lf = fl; lv = vm;
            fflush(stdout);
        }
    }
    printf("end %d %d\n", last_used, jn);
    return 0;
}
