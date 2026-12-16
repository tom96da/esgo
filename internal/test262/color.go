// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package test262

import (
	"io"
	"strings"
)

// The escape sequences of the styles and colors of the report.
const (
	sgrBold      = "\x1b[1m"
	sgrDim       = "\x1b[2m"
	sgrIntensity = "\x1b[22m"
	sgrBlack     = "\x1b[30m"
	sgrRed       = "\x1b[31m"
	sgrGreen     = "\x1b[32m"
	sgrYellow    = "\x1b[33m"
	sgrCyan      = "\x1b[36m"
	sgrGray      = "\x1b[90m"
	sgrColorEnd  = "\x1b[39m"
	sgrBgGreen   = "\x1b[42m"
	sgrBgYellow  = "\x1b[43m"
	sgrBgMagenta = "\x1b[45m"
	sgrBgCyan    = "\x1b[46m"
	sgrBgEnd     = "\x1b[49m"
)

// palette styles text, or leaves it as it is when colors are off. A style around text that ends the
// same style inside starts it again there, so that an inner style does not end the outer one.
type palette struct{ on bool }

// newPalette turns colors on as color says, and for the automatic choice when out is a terminal.
func newPalette(out io.Writer, color Color) palette {
	return palette{on: color == ColorOn || color == ColorAuto && isTerminal(out)}
}

func (p palette) style(begin, end, again, text string) string {
	if !p.on || text == "" {
		return text
	}
	return begin + strings.ReplaceAll(text, end, again) + end
}

func (p palette) bold(text string) string {
	return p.style(sgrBold, sgrIntensity, sgrIntensity+sgrBold, text)
}

func (p palette) dim(text string) string {
	return p.style(sgrDim, sgrIntensity, sgrIntensity+sgrDim, text)
}

func (p palette) black(text string) string {
	return p.style(sgrBlack, sgrColorEnd, sgrBlack, text)
}

func (p palette) red(text string) string {
	return p.style(sgrRed, sgrColorEnd, sgrRed, text)
}

func (p palette) green(text string) string {
	return p.style(sgrGreen, sgrColorEnd, sgrGreen, text)
}

func (p palette) yellow(text string) string {
	return p.style(sgrYellow, sgrColorEnd, sgrYellow, text)
}

func (p palette) cyan(text string) string {
	return p.style(sgrCyan, sgrColorEnd, sgrCyan, text)
}

func (p palette) gray(text string) string {
	return p.style(sgrGray, sgrColorEnd, sgrGray, text)
}

// label draws the name of a group in black on a background that the name picks.
func (p palette) label(name string) string {
	if !p.on {
		return "|" + name + "| "
	}
	backgrounds := [...]string{sgrBgYellow, sgrBgCyan, sgrBgGreen, sgrBgMagenta}
	index := 0
	for i, c := range name {
		index += int(c) + i
	}
	bg := backgrounds[index%len(backgrounds)]
	return p.black(p.style(bg, sgrBgEnd, bg, " "+name+" ")) + " "
}
