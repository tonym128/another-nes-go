package nesconvert

import (
	"fmt"
	"strconv"
	"strings"
)

// PartReport is one part's entry in the converter's JSON report.
type PartReport struct {
	Pid           int
	ColourPlans   int
	Bytecode      int
	Polygons      int
	Polygons2     int
	Bitmaps       int
	SoundsIgnored int
	MusicIgnored  int
	UnreadableAt  []int
	Lut           [16]int
}

// Report is the converter's JSON report (the Python's report dict).
type Report struct {
	Parts       []PartReport
	BanksUsed   int
	RomKB       int
	DataBanks   int
	DPCMSamples int
	DPCMBanks   int
}

// JSON renders the report exactly like Python's json.dump(report, indent=1)
// (no trailing newline, keys in insertion order).
func (r *Report) JSON() []byte {
	var b strings.Builder
	b.WriteString("{\n")
	b.WriteString(" \"parts\": ")
	if len(r.Parts) == 0 {
		b.WriteString("{}")
	} else {
		b.WriteString("{\n")
		for i, p := range r.Parts {
			b.WriteString("  \"" + strconv.Itoa(p.Pid) + "\": {\n")
			b.WriteString("   \"colour_plans\": " + strconv.Itoa(p.ColourPlans) + ",\n")
			b.WriteString("   \"bytecode\": " + strconv.Itoa(p.Bytecode) + ",\n")
			b.WriteString("   \"polygons\": " + strconv.Itoa(p.Polygons) + ",\n")
			b.WriteString("   \"polygons2\": " + strconv.Itoa(p.Polygons2) + ",\n")
			b.WriteString("   \"bitmaps\": " + strconv.Itoa(p.Bitmaps) + ",\n")
			b.WriteString("   \"sounds_ignored\": " + strconv.Itoa(p.SoundsIgnored) + ",\n")
			b.WriteString("   \"music_ignored\": " + strconv.Itoa(p.MusicIgnored) + ",\n")
			b.WriteString("   \"unreadable_at\": ")
			writeIntList(&b, p.UnreadableAt, 3)
			b.WriteString(",\n")
			b.WriteString("   \"lut\": ")
			lut := make([]int, 16)
			copy(lut, p.Lut[:])
			writeIntList(&b, lut, 3)
			b.WriteString("\n  }")
			if i < len(r.Parts)-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(" }")
	}
	b.WriteString(",\n \"banks\": {\n")
	b.WriteString("  \"used\": " + strconv.Itoa(r.BanksUsed) + ",\n")
	b.WriteString("  \"rom_kb\": " + strconv.Itoa(r.RomKB) + ",\n")
	b.WriteString("  \"data_banks\": " + strconv.Itoa(r.DataBanks))
	if r.DPCMSamples > 0 || r.DPCMBanks > 0 {
		b.WriteString(",\n  \"dpcm_samples\": " + strconv.Itoa(r.DPCMSamples))
		b.WriteString(",\n  \"dpcm_banks\": " + strconv.Itoa(r.DPCMBanks))
	}
	b.WriteString("\n }\n}")
	return []byte(b.String())
}

// writeIntList is json.dump's layout for a list of ints at indent level
// level (each element on its own line at level+1).
func writeIntList(b *strings.Builder, list []int, level int) {
	if len(list) == 0 {
		b.WriteString("[]")
		return
	}
	pad := strings.Repeat(" ", level+1)
	closePad := strings.Repeat(" ", level)
	b.WriteString("[\n")
	for i, v := range list {
		b.WriteString(pad + strconv.Itoa(v))
		if i < len(list)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(closePad + "]")
}

// lutRepr is Python's repr of the LUT list, for the log line.
func lutRepr(lut [16]int) string {
	s := "["
	for i, v := range lut {
		if i > 0 {
			s += ", "
		}
		s += strconv.Itoa(v)
	}
	return s + "]"
}

// hexList is ', '.join('0x%04X' % b for b in xs).
func hexList(xs []int) string {
	parts := make([]string, len(xs))
	for i, v := range xs {
		parts[i] = fmt.Sprintf("0x%04X", v)
	}
	return strings.Join(parts, ", ")
}
