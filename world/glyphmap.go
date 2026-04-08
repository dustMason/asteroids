package world

import _ "embed"

//go:generate go run ../tools/glyphmap -out glyphmap.txt

//go:embed glyphmap.txt
var glyphMapText string

var shapeGlyphs = loadShapeGlyphs(glyphMapText)

func shapeGlyph(mask uint8) string {
	return shapeGlyphs[mask]
}

func loadShapeGlyphs(text string) [256]string {
	var glyphs [256]string
	n := 0
	for _, glyph := range text {
		if glyph == '\n' || glyph == '\r' {
			continue
		}
		if n >= len(glyphs) {
			panic("glyph map has more than 256 glyphs")
		}
		glyphs[n] = string(glyph)
		n++
	}
	if n != len(glyphs) {
		panic("glyph map does not contain 256 glyphs")
	}
	return glyphs
}
