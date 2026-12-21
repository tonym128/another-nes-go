package awbase

import "strings"

// Glyph is the 3x4 font cell: four rows of three pixels.
type Glyph [4][3]bool

var glyphParsed map[byte]Glyph

func init() {
	glyphParsed = make(map[byte]Glyph, len(glyphsSrc))
	for c, s := range glyphsSrc {
		var g Glyph
		rows := strings.Split(s, " ")
		for r, row := range rows {
			if r > 3 {
				break
			}
			for k := 0; k < len(row) && k < 3; k++ {
				g[r][k] = row[k] == '#'
			}
		}
		glyphParsed[c] = g
	}
}

// GlyphSrc is the raw "."/"#" glyph source for an ASCII character (the
// string build_runtime.py's GLYPHS holds); used to regenerate font.inc.
func GlyphSrc(c byte) string { return glyphsSrc[c] }

// GlyphFor is GLYPHS.get(ch.upper(), GLYPHS[' ']): the cell for a character
// (ASCII letters upper-case; anything else is the space glyph).
func GlyphFor(ch rune) Glyph {
	if ch >= 'a' && ch <= 'z' {
		ch -= 32
	}
	if ch < 0 || ch > 255 {
		return glyphParsed[' ']
	}
	return glyphParsed[byte(ch)]
}
