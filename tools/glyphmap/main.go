package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
)

func main() {
	out := flag.String("out", "world/glyphmap.txt", "generated glyph map text file to write")
	flag.Parse()

	table := buildGlyphTable()
	src := renderText(table)

	if err := os.WriteFile(*out, src, 0644); err != nil {
		fatal(err)
	}
}

func buildGlyphTable() [256]rune {
	var table [256]rune

	for target := range table {
		if target == 0 {
			table[target] = ' '
			continue
		}
		table[target] = brailleRune(uint8(target))
	}

	return table
}

func brailleRune(mask uint8) rune {
	var dots uint8
	rowMajorToBraille := [8]uint{0, 3, 1, 4, 2, 5, 6, 7}
	for bit, brailleBit := range rowMajorToBraille {
		if mask&(1<<uint(bit)) != 0 {
			dots |= 1 << brailleBit
		}
	}
	return '\u2800' + rune(dots)
}

func renderText(table [256]rune) []byte {
	var buf bytes.Buffer
	for row := 0; row < 16; row++ {
		for col := 0; col < 16; col++ {
			buf.WriteRune(table[row*16+col])
		}
		buf.WriteString("\n")
	}
	return buf.Bytes()
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
