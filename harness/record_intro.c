/* Headless NES intro recorder: runs a ROM in agnes with cycle-accurate 2A03 +
 * MMC5 audio synthesis, dumping 704x448 RGB24 video (176x112 window crop x4)
 * and 48 kHz mono/stereo PCM WAV. Stops when cur_part leaves start_part
 * (e.g. 16001 -> 16002) or after max_frames.
 *
 *   record_intro ROM VIDEO_RAW AUDIO_WAV CUR_PART_HEX [MAX_FRAMES [WIN_ROW]]
 */
#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "agnes.c"

#define CPU_HZ    1789772.7272727273
#define SAMPLE_HZ 48000.0
#define SCALE     4
#define CROP_W    176
#define CROP_H    112
#define OUT_W     (CROP_W * SCALE)
#define OUT_H     (CROP_H * SCALE)

static const uint8_t DUTY[4][8] = {
    {0, 1, 0, 0, 0, 0, 0, 0},
    {0, 1, 1, 0, 0, 0, 0, 0},
    {0, 1, 1, 1, 1, 0, 0, 0},
    {1, 0, 0, 1, 1, 1, 1, 1},
};

static const uint8_t TRI_SEQ[32] = {
    15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0,
     0, 1, 2, 3, 4, 5,6,7,8,9,10,11,12,13,14,15
};

static const uint16_t NOISE_PERIOD[16] = {
    4, 8, 16, 32, 64, 96, 128, 160, 202, 254, 380, 508, 762, 1016, 2034, 4068
};

static const uint16_t DMC_PERIOD[16] = {
    428, 380, 340, 320, 286, 254, 226, 214,
    190, 160, 142, 128, 106,  84,  72,  54
};

typedef struct {
    uint8_t duty;
    uint8_t vol;
    uint16_t period;
    uint16_t timer;
    uint8_t step;
    int enabled;
    int is_mmc5;
} pulse_t;

typedef struct {
    uint16_t period;
    uint16_t timer;
    uint8_t step;
    uint8_t linear_val;
    int enabled;
    int active;
} tri_t;

typedef struct {
    uint8_t vol;
    uint8_t mode;
    uint16_t period;
    uint16_t timer;
    uint16_t lfsr;
    int enabled;
} noise_t;

typedef struct {
    uint8_t flags;           /* bit 7 IRQ, bit 6 loop */
    uint16_t period;         /* CPU cycles per bit */
    uint16_t timer;
    uint8_t output_level;    /* 7-bit DAC 0..127 */
    uint16_t sample_addr;    /* $C000 + ($4012 * 64) */
    uint16_t sample_len;     /* ($4013 * 16) + 1 */
    uint16_t curr_addr;
    uint16_t bytes_remaining;
    uint8_t shift_reg;
    uint8_t bits_remaining;
    int silence;
    int enabled;
    uint32_t triggers;
    uint32_t bytes_fetched;
    uint8_t min_dac;
    uint8_t max_dac;
    int dac_seen;
    uint8_t last_rate;
    uint16_t last_addr;
    uint16_t last_len;
    uint8_t last_bank;
} dmc_t;

typedef struct {
    pulse_t p[2];
    pulse_t mp[2];
    tri_t tri;
    noise_t noise;
    dmc_t dmc;
    agnes_t *nes;
    int odd_cycle;
    double cyc_acc;
    double cyc_per_sample;
    double mix_sum;
    int mix_cnt;
    double hp_prev_in;
    double hp_prev_out;
    double lp_state;
    FILE *wav;
    uint32_t samples_written;
} synth_t;

static void pulse_write(pulse_t *p, int reg, uint8_t val) {
    switch (reg) {
        case 0:
            p->duty = (val >> 6) & 3;
            p->vol = val & 0x0F;
            break;
        case 1:
            break;
        case 2:
            p->period = (p->period & 0x700) | val;
            break;
        case 3:
            p->period = (p->period & 0x0FF) | ((uint16_t)(val & 7) << 8);
            p->step = 0;
            p->timer = p->period;
            break;
    }
}

static void apu_write(void *user, uint16_t addr, uint8_t val) {
    synth_t *s = (synth_t *)user;
    if (addr >= 0x4000 && addr <= 0x4003) {
        pulse_write(&s->p[0], addr - 0x4000, val);
    } else if (addr >= 0x4004 && addr <= 0x4007) {
        pulse_write(&s->p[1], addr - 0x4004, val);
    } else if (addr == 0x4008) {
        s->tri.linear_val = val & 0x7F;
        if (s->tri.linear_val == 0) s->tri.active = 0;
        else if (val & 0x80) s->tri.active = 1;
    } else if (addr == 0x400A) {
        s->tri.period = (s->tri.period & 0x700) | val;
    } else if (addr == 0x400B) {
        s->tri.period = (s->tri.period & 0x0FF) | ((uint16_t)(val & 7) << 8);
        s->tri.active = (s->tri.linear_val > 0);
    } else if (addr == 0x400C) {
        s->noise.vol = val & 0x0F;
    } else if (addr == 0x400E) {
        s->noise.mode = (val >> 7) & 1;
        s->noise.period = NOISE_PERIOD[val & 0x0F];
    } else if (addr == 0x400F) {
        /* length reload; runtime uses constant volume + halt */
    } else if (addr == 0x4010) {
        s->dmc.flags = val & 0xC0;
        s->dmc.last_rate = val & 0x0F;
        s->dmc.period = DMC_PERIOD[s->dmc.last_rate];
    } else if (addr == 0x4011) {
        s->dmc.output_level = val & 0x7F;
    } else if (addr == 0x4012) {
        s->dmc.sample_addr = (uint16_t)(0xC000u + ((uint16_t)val << 6));
    } else if (addr == 0x4013) {
        s->dmc.sample_len = (uint16_t)(((uint16_t)val << 4) + 1u);
    } else if (addr == 0x4015) {
        s->p[0].enabled = (val & 1) != 0;
        s->p[1].enabled = (val & 2) != 0;
        s->tri.enabled  = (val & 4) != 0;
        s->noise.enabled = (val & 8) != 0;
        s->dmc.enabled = (val & 16) != 0;
        if (!s->tri.enabled) s->tri.active = 0;
        if (!s->dmc.enabled) {
            s->dmc.bytes_remaining = 0;
        } else if (s->dmc.bytes_remaining == 0) {
            s->dmc.curr_addr = s->dmc.sample_addr;
            s->dmc.bytes_remaining = s->dmc.sample_len;
            s->dmc.last_addr = s->dmc.sample_addr;
            s->dmc.last_len = s->dmc.sample_len;
            s->dmc.triggers++;
            if (s->nes) {
                s->dmc.last_bank = s->nes->mapper.m5.prg_regs[3] & 0x7F;
            }
            if (s->dmc.silence) {
                s->dmc.bits_remaining = 0;
            }
            printf("  [DMC trigger #%u] bank=%u addr=$%04X len=%u rate=$%02X\n",
                   s->dmc.triggers, s->dmc.last_bank, s->dmc.last_addr,
                   s->dmc.last_len, s->dmc.last_rate);
            fflush(stdout);
        }
    } else if (addr >= 0x5000 && addr <= 0x5003) {
        pulse_write(&s->mp[0], addr - 0x5000, val);
    } else if (addr >= 0x5004 && addr <= 0x5007) {
        pulse_write(&s->mp[1], addr - 0x5004, val);
    } else if (addr == 0x5015) {
        s->mp[0].enabled = (val & 1) != 0;
        s->mp[1].enabled = (val & 2) != 0;
    }
}

static uint8_t apu_read(void *user, uint16_t addr) {
    synth_t *s = (synth_t *)user;
    if (addr == 0x4015) {
        return s->dmc.bytes_remaining > 0 ? 0x10 : 0x00;
    }
    return 0;
}

static inline void step_pulse(pulse_t *p) {
    if (p->timer == 0) {
        p->timer = p->period;
        p->step = (p->step + 1) & 7;
    } else {
        p->timer--;
    }
}

static inline int out_pulse(const pulse_t *p) {
    if (!p->enabled || p->vol == 0) return 0;
    if (!p->is_mmc5 && (p->period < 8 || p->period > 0x7FF)) return 0;
    if (p->is_mmc5 && p->period < 2) return 0;
    return DUTY[p->duty][p->step] ? p->vol : 0;
}

static void apu_clock(void *user, int cpu_cycles) {
    synth_t *s = (synth_t *)user;
    for (int c = 0; c < cpu_cycles; c++) {
        /* Triangle clocks every CPU cycle */
        if (s->tri.enabled && s->tri.active && s->tri.period >= 2) {
            if (s->tri.timer == 0) {
                s->tri.timer = s->tri.period;
                s->tri.step = (s->tri.step + 1) & 31;
            } else {
                s->tri.timer--;
            }
        }
        /* Noise clocks every CPU cycle */
        if (s->noise.timer == 0) {
            s->noise.timer = s->noise.period ? s->noise.period : 4;
            uint16_t fb = (s->noise.lfsr & 1) ^ ((s->noise.lfsr >> (s->noise.mode ? 6 : 1)) & 1);
            s->noise.lfsr = (s->noise.lfsr >> 1) | (fb << 14);
        } else {
            s->noise.timer--;
        }
        /* DMC clocks every CPU cycle (1 bit per DMC_PERIOD[rate]) */
        if (s->dmc.timer == 0) {
            s->dmc.timer = s->dmc.period ? s->dmc.period : 428;
            if (!s->dmc.silence) {
                if (s->dmc.shift_reg & 1) {
                    if (s->dmc.output_level <= 125) s->dmc.output_level += 2;
                } else {
                    if (s->dmc.output_level >= 2) s->dmc.output_level -= 2;
                }
                if (!s->dmc.dac_seen) {
                    s->dmc.min_dac = s->dmc.max_dac = s->dmc.output_level;
                    s->dmc.dac_seen = 1;
                } else {
                    if (s->dmc.output_level < s->dmc.min_dac) s->dmc.min_dac = s->dmc.output_level;
                    if (s->dmc.output_level > s->dmc.max_dac) s->dmc.max_dac = s->dmc.output_level;
                }
            }
            s->dmc.shift_reg >>= 1;
            if (s->dmc.bits_remaining == 0) {
                s->dmc.bits_remaining = 8;
                if (s->dmc.bytes_remaining > 0 && s->nes) {
                    s->dmc.shift_reg = mapper_read(s->nes, s->dmc.curr_addr);
                    s->dmc.bytes_fetched++;
                    s->dmc.curr_addr = (s->dmc.curr_addr == 0xFFFF) ? 0x8000 : (uint16_t)(s->dmc.curr_addr + 1);
                    s->dmc.bytes_remaining--;
                    s->dmc.silence = 0;
                    if (s->dmc.bytes_remaining == 0 && (s->dmc.flags & 0x40)) {
                        s->dmc.curr_addr = s->dmc.sample_addr;
                        s->dmc.bytes_remaining = s->dmc.sample_len;
                    }
                } else {
                    s->dmc.silence = 1;
                }
            }
            s->dmc.bits_remaining--;
        } else {
            s->dmc.timer--;
        }
        /* Pulses clock every 2 CPU cycles */
        s->odd_cycle ^= 1;
        if (s->odd_cycle) {
            step_pulse(&s->p[0]);
            step_pulse(&s->p[1]);
            step_pulse(&s->mp[0]);
            step_pulse(&s->mp[1]);
        }

        /* Mix instantaneous NES DAC output */
        int p_sum = out_pulse(&s->p[0]) + out_pulse(&s->p[1]);
        int m_sum = out_pulse(&s->mp[0]) + out_pulse(&s->mp[1]);
        int t_val = (s->tri.enabled && s->tri.active && s->tri.period >= 2) ? TRI_SEQ[s->tri.step] : 0;
        int n_val = (s->noise.enabled && (s->noise.lfsr & 1) == 0) ? s->noise.vol : 0;
        int d_val = s->dmc.output_level;

        double p_out = p_sum ? (95.88 / (8128.0 / p_sum + 100.0)) : 0.0;
        double m_out = m_sum ? (95.88 / (8128.0 / m_sum + 100.0)) : 0.0;
        double tnd_in = t_val / 8227.0 + n_val / 12241.0 + d_val / 22638.0;
        double tnd_out = tnd_in > 0.0 ? (159.79 / (1.0 / tnd_in + 100.0)) : 0.0;

        s->mix_sum += (p_out + tnd_out + m_out * 0.90);
        s->mix_cnt++;
        s->cyc_acc += 1.0;

        if (s->cyc_acc >= s->cyc_per_sample) {
            s->cyc_acc -= s->cyc_per_sample;
            double x = (s->mix_cnt > 0) ? (s->mix_sum / s->mix_cnt) : 0.0;
            s->mix_sum = 0.0;
            s->mix_cnt = 0;

            /* 1st-order DC-blocking high-pass (~37 Hz) + gentle 14 kHz low-pass */
            double hp = 0.9951 * (s->hp_prev_out + x - s->hp_prev_in);
            s->hp_prev_in = x;
            s->hp_prev_out = hp;
            s->lp_state += 0.65 * (hp - s->lp_state);

            double out = s->lp_state * 1.15;
            if (out > 0.98) out = 0.98;
            if (out < -0.98) out = -0.98;
            int16_t pcm = (int16_t)(out * 32767.0);
            int16_t stereo[2] = {pcm, pcm};
            fwrite(stereo, sizeof(int16_t), 2, s->wav);
            s->samples_written++;
        }
    }
}

static void write_wav_header(FILE *f, uint32_t samples) {
    uint32_t data_bytes = samples * 4;
    uint32_t riff_size = 36 + data_bytes;
    uint16_t fmt = 1, ch = 2, align = 4, bits = 16;
    uint32_t sr = (uint32_t)SAMPLE_HZ, br = sr * align, fmt_sz = 16;
    fseek(f, 0, SEEK_SET);
    fwrite("RIFF", 1, 4, f); fwrite(&riff_size, 4, 1, f);
    fwrite("WAVEfmt ", 1, 8, f); fwrite(&fmt_sz, 4, 1, f);
    fwrite(&fmt, 2, 1, f); fwrite(&ch, 2, 1, f);
    fwrite(&sr, 4, 1, f); fwrite(&br, 4, 1, f);
    fwrite(&align, 2, 1, f); fwrite(&bits, 2, 1, f);
    fwrite("data", 1, 4, f); fwrite(&data_bytes, 4, 1, f);
}

int main(int argc, char **argv) {
    if (argc < 5) {
        fprintf(stderr, "usage: record_intro ROM VIDEO_RAW AUDIO_WAV CUR_PART_HEX [MAX_FRAMES [WIN_ROW]]\n");
        return 2;
    }
    FILE *rf = fopen(argv[1], "rb");
    if (!rf) { perror(argv[1]); return 1; }
    fseek(rf, 0, SEEK_END); long rsz = ftell(rf); fseek(rf, 0, SEEK_SET);
    uint8_t *rom = malloc(rsz);
    if (fread(rom, 1, rsz, rf) != (size_t)rsz) { fprintf(stderr, "short rom read\n"); return 1; }
    fclose(rf);

    FILE *vf = fopen(argv[2], "wb");
    FILE *af = fopen(argv[3], "wb");
    if (!vf || !af) { perror("output"); return 1; }
    write_wav_header(af, 0);

    int a_part = (int)strtol(argv[4], NULL, 16);
    int max_frames = argc > 5 ? atoi(argv[5]) : 14000;
    int win_row = argc > 6 ? atoi(argv[6]) : 8;
    int crop_x0 = 40;
    int crop_y0 = win_row * 8 - 8;
    if (crop_y0 < 0) crop_y0 = 0;
    if (crop_y0 + CROP_H > 240) crop_y0 = 240 - CROP_H;

    synth_t synth;
    memset(&synth, 0, sizeof(synth));
    synth.mp[0].is_mmc5 = 1;
    synth.mp[1].is_mmc5 = 1;
    synth.noise.lfsr = 1;
    synth.noise.period = NOISE_PERIOD[0];
    synth.dmc.silence = 1;
    synth.dmc.period = DMC_PERIOD[0];
    synth.dmc.timer = DMC_PERIOD[0];
    synth.dmc.bits_remaining = 8;
    synth.cyc_per_sample = CPU_HZ / SAMPLE_HZ;
    synth.wav = af;

    agnes_t *nes = agnes_make();
    if (!agnes_load_ines_data(nes, rom, rsz)) { fprintf(stderr, "failed to load ROM\n"); return 1; }
    synth.nes = nes;
    agnes_set_apu_hooks(apu_write, apu_read, apu_clock, &synth);
    agnes_input_t none = {0};
    agnes_set_input(nes, &none, NULL);

    uint8_t *framebuf = malloc(OUT_W * OUT_H * 3);
    int start_part = -1;
    int recorded = 0;

    for (int fr = 1; fr <= max_frames; fr++) {
        bool nf = false;
        while (!nf) {
            if (!agnes_tick(nes, &nf)) {
                fprintf(stderr, "CPU stopped at frame %d\n", fr);
                goto done;
            }
        }
        int cur_part = nes->ram[a_part];
        if (fr == 30) start_part = cur_part;
        if (start_part >= 0 && fr > 60 && cur_part != start_part) {
            /* Intro finished and switched to gameplay part! */
            break;
        }
        /* Nearest-neighbor 4x crop (176x112 -> 704x448 RGB24) */
        for (int y = 0; y < CROP_H; y++) {
            int sy = crop_y0 + y;
            for (int x = 0; x < CROP_W; x++) {
                agnes_color_t c = agnes_get_screen_pixel(nes, crop_x0 + x, sy);
                for (int dy = 0; dy < SCALE; dy++) {
                    uint8_t *dst = framebuf + ((y * SCALE + dy) * OUT_W + x * SCALE) * 3;
                    for (int dx = 0; dx < SCALE; dx++) {
                        dst[dx * 3 + 0] = c.r;
                        dst[dx * 3 + 1] = c.g;
                        dst[dx * 3 + 2] = c.b;
                    }
                }
            }
        }
        fwrite(framebuf, 1, OUT_W * OUT_H * 3, vf);
        recorded++;
        if (fr % 1800 == 0) {
            printf("  recorded %d frames (%.1f s, part %d)\n", recorded, recorded / 60.0988, 16000 + cur_part);
            fflush(stdout);
        }
    }

done:
    write_wav_header(af, synth.samples_written);
    fclose(af);
    fclose(vf);
    free(framebuf);
    free(rom);
    agnes_destroy(nes);
    printf("Recorded %d frames (%.2f s), %u audio samples (%.2f s)\n",
           recorded, recorded / 60.0988, synth.samples_written, synth.samples_written / SAMPLE_HZ);
    printf("DMC stats: %u triggers, %u bytes fetched, DAC range %u..%u (seen=%d)\n",
           synth.dmc.triggers, synth.dmc.bytes_fetched,
           synth.dmc.min_dac, synth.dmc.max_dac, synth.dmc.dac_seen);
    return 0;
}
