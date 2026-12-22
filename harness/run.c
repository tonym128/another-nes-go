/* Headless test runner: agnes (MIT, see LICENSE.agnes; MMC5 support from CHGame)
 * runs an awnes ROM, presses buttons on a schedule, saves screenshots and prints
 * a per-second log of the runtime's counters.
 *
 *   run ROM FRAMES OUTDIR ZP_FRAMES ZP_VMFRAMES ZP_PART [frame:buttons ...] [shot:frame ...]
 * buttons: hex, bit 0 A, 1 B, 2 Select, 3 Start, 4 Up, 5 Down, 6 Left, 7 Right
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

int main(int argc, char **argv) {
    if (argc < 7) { fprintf(stderr, "usage: see run.c\n"); return 2; }
    FILE *f = fopen(argv[1], "rb");
    if (!f) { perror(argv[1]); return 1; }
    fseek(f, 0, SEEK_END); long n = ftell(f); fseek(f, 0, SEEK_SET);
    uint8_t *rom = malloc(n); fread(rom, 1, n, f); fclose(f);
    int frames = atoi(argv[2]);
    const char *out = argv[3];
    int zf = strtol(argv[4], 0, 16), zv = strtol(argv[5], 0, 16), zp = strtol(argv[6], 0, 16);
    int inp_at[64], inp_val[64], ninp = 0, shots[256], nshots = 0;
    for (int i = 7; i < argc; i++) {
        if (!strncmp(argv[i], "shot:", 5)) shots[nshots++] = atoi(argv[i] + 5);
        else { inp_at[ninp] = atoi(argv[i]); inp_val[ninp++] = strtol(strchr(argv[i], ':') + 1, 0, 16); }
    }
    agnes_t *nes = agnes_make(); int poff = getenv("PACEOFF") ? strtol(getenv("PACEOFF"),0,16) : 0;
    if (!agnes_load_ines_data(nes, rom, n)) { fprintf(stderr, "load failed\n"); return 1; }
    int buttons = 0, last_f = 0, last_v = 0;
    printf("second part flips vmframes\n");
    for (int fr = 1; fr <= frames; fr++) {
        for (int i = 0; i < ninp; i++) if (inp_at[i] == fr) buttons = inp_val[i];
        agnes_input_t in = { .a = buttons & 1, .b = buttons >> 1 & 1, .select = buttons >> 2 & 1,
            .start = buttons >> 3 & 1, .up = buttons >> 4 & 1, .down = buttons >> 5 & 1,
            .left = buttons >> 6 & 1, .right = buttons >> 7 & 1 };
        agnes_set_input(nes, &in, NULL); if (poff) nes->ram[poff] = 1;
        if (getenv("TRACE")) {
            int tpc = strtol(getenv("TRACE"), 0, 16); bool nf = false;
            while (!nf) {
                if (getenv("ALLPC") && fr < 400) { uint16_t ip2 = nes->ram[0x19] | nes->ram[0x1A] << 8; if (ip2 >= 0x805e && ip2 <= 0x8063) printf("  pc=%04x ip=%04x a=%02x\n", nes->cpu.pc, ip2, nes->cpu.acc); }
                if (nes->cpu.pc == tpc && fr < 400) {
                    uint16_t ip = nes->ram[0x19] | nes->ram[0x1A] << 8;
                    printf("t%02x ip=%04x bank=%02x op=%02x a=%02x\n", nes->ram[0x21], ip, nes->ram[0x1C], cpu_read8(&nes->cpu, ip), nes->cpu.acc);
                }
                if (!agnes_tick(nes, &nf)) return 1;
            }
        } else if (!agnes_next_frame(nes)) { printf("CPU stopped at frame %d\n", fr); return 1; }
        for (int i = 0; i < nshots; i++) if (shots[i] == fr) {
            char p[512]; snprintf(p, sizeof p, "%s/frame%05d.ppm", out, fr); save_ppm(nes, p);
        }
        if (fr % 60 == 0) {
            int fl = nes->ram[zf] | nes->ram[zf + 1] << 8, vm = nes->ram[zv] | nes->ram[zv + 1] << 8;
            printf("%d %d %d %d\n", fr / 60, 16000 + nes->ram[zp], fl - last_f, vm - last_v);
            last_f = fl; last_v = vm;
            fflush(stdout);
        }
    }
    if (getenv("DUMP")) { FILE *d = fopen(getenv("DUMP"), "wb"); fwrite(nes->ram, 1, 2048, d); fwrite(nes->mapper.m5.prg_ram, 1, 65536, d); fclose(d); }
    return 0;
}
