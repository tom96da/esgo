// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

// Command gen writes the tables of package ucd from the Unicode Character Database.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	base      = "https://www.unicode.org/Public/"
	timeout   = 2 * time.Minute
	mode      = 0o644
	separator = "|"
)

const lineWidth = 100 // The longest text of a row.

const pairsOfLine = 8 // The most pairs of a starter and a composite in a line.

const (
	dataFile    = "UnicodeData.txt"
	casingFile  = "SpecialCasing.txt"
	derivedFile = "DerivedNormalizationProps.txt"
)

const casingFields = 5 // The fields of an unconditional line of SpecialCasing.txt, with its empty last one.

// The fields of UnicodeData.txt.
const (
	classField         = 3
	decompositionField = 5
)

const upperField = 3 // The field of SpecialCasing.txt.

var errChanged = errors.New("the file is not the one this program was written against")

// sums are the SHA-256 of the files, so that a file that was changed upstream stops the program.
func sums() map[string]string {
	return map[string]string{
		"15.0.0/" + dataFile:    "806e9aed65037197f1ec85e12be6e8cd870fc5608b4de0fffd990f689f376a73",
		"15.0.0/" + casingFile:  "78b29c64b5840d25c11a9f31b665ee551b8a499eca6c70d770fcad7dd710f494",
		"15.0.0/" + derivedFile: "d5687a48c95c7d6e1ec59cb29c0f2e8b052018eb069a4371b7368d0561e12a29",
		"17.0.0/" + dataFile:    "2e1efc1dcb59c575eedf5ccae60f95229f706ee6d031835247d843c11d96470c",
		"17.0.0/" + casingFile:  "efc25faf19de21b92c1194c111c932e03d2a5eaf18194e33f1156e96de4c9588",
		"17.0.0/" + derivedFile: "71fd6a206a2c0cdd41feb6b7f656aa31091db45e9cedc926985d718397f9e488",
	}
}

type generator struct {
	version string
	tag     string // The build constraint of the file.
	files   map[string][]byte

	classes       map[rune]uint8
	canonical     map[rune][]rune // The mappings of UnicodeData.txt.
	compatibility map[rune][]rune
}

func main() {
	version := flag.String("version", "", "Unicode version")
	tag := flag.String("tag", "", "build constraint of the file")
	out := flag.String("out", "", "file to write")
	flag.Parse()
	if err := run(*version, *tag, *out); err != nil {
		log.Fatal(err) //nolint:forbidigo // a command reports its failure and ends
	}
}

func run(version, tag, out string) error {
	gen := &generator{
		version: version, tag: tag, files: map[string][]byte{},
		classes: map[rune]uint8{}, canonical: map[rune][]rune{}, compatibility: map[rune][]rune{},
	}
	for _, name := range []string{dataFile, casingFile, derivedFile} {
		if err := gen.fetch(name); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	gen.readData()
	source, err := format.Source(gen.render())
	if err != nil {
		return fmt.Errorf("format: %w", err)
	}
	if err := os.WriteFile(out, source, mode); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

func (g *generator) fetch(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+g.version+"/ucd/"+name, http.NoBody)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("read: %w", err)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != sums()[g.version+"/"+name] {
		return errChanged
	}
	g.files[name] = data
	return nil
}

// records calls yield with the fields of each data line of a file.
func (g *generator) records(name string, yield func(fields []string)) {
	scanner := bufio.NewScanner(bytes.NewReader(g.files[name]))
	for scanner.Scan() {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, ";")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		yield(fields)
	}
}

func parseRunes(text string) []rune {
	var runes []rune
	for field := range strings.FieldsSeq(text) {
		r, err := strconv.ParseInt(field, 16, 32)
		if err != nil {
			log.Fatal(err) //nolint:forbidigo,revive // a command reports its failure and ends
		}
		runes = append(runes, rune(r))
	}
	return runes
}

func (g *generator) readData() {
	g.records(dataFile, func(fields []string) {
		r := parseRunes(fields[0])[0]
		if class, _ := strconv.ParseUint(fields[classField], 10, 8); class != 0 {
			g.classes[r] = uint8(class)
		}
		mapping := fields[decompositionField]
		if tag, rest, tagged := strings.Cut(mapping, "> "); tagged && tag != "" {
			g.compatibility[r] = parseRunes(rest)
		} else if mapping != "" {
			g.canonical[r] = parseRunes(mapping)
		}
	})
}

func (g *generator) render() []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by gen from the Unicode Character Database %s. DO NOT EDIT.\n\n", g.version)
	b.WriteString("// Copyright \u00a9 1991-2026 Unicode, Inc.\n// SPDX-License-Identifier: Unicode-3.0\n\n")
	fmt.Fprintf(&b, "//go:build %s\n\npackage ucd\n\n", g.tag)
	canonical, compatibility := g.full()
	writeMappings(&b, "canonical", "the full canonical decompositions", canonical)
	writeMappings(&b, "compatibility", "the full compatibility decompositions that differ from the canonical ones",
		compatibility)
	g.writeCompositions(&b)
	g.writeClasses(&b)
	b.WriteString("// uppercase has the uppercase of the characters for which it is several characters.\n")
	writeRows(&b, "uppercase", g.uppercase(), separator)
	return b.Bytes()
}

// full returns the full decompositions in canonical order.
func (g *generator) full() (map[rune][]rune, map[rune][]rune) {
	canonical, compatibility := map[rune][]rune{}, map[rune][]rune{}
	for r := range g.canonical {
		canonical[r] = g.ordered(g.decomposed(r, false))
	}
	for _, r := range slices.Concat(slices.Collect(maps.Keys(g.canonical)), slices.Collect(maps.Keys(g.compatibility))) {
		if mapping := g.ordered(g.decomposed(r, true)); !slices.Equal(mapping, canonical[r]) {
			compatibility[r] = mapping
		}
	}
	return canonical, compatibility
}

func (g *generator) decomposed(r rune, compatibility bool) []rune {
	mapping := g.canonical[r]
	if mapping == nil && compatibility {
		mapping = g.compatibility[r]
	}
	if mapping == nil {
		return []rune{r}
	}
	var full []rune
	for _, to := range mapping {
		full = append(full, g.decomposed(to, compatibility)...)
	}
	return full
}

// ordered sorts each run of characters that are no starters by their class.
func (g *generator) ordered(runes []rune) []rune {
	for i := 1; i < len(runes); i++ {
		for j := i; j > 0 && g.classes[runes[j]] != 0 && g.classes[runes[j-1]] > g.classes[runes[j]]; j-- {
			runes[j], runes[j-1] = runes[j-1], runes[j]
		}
	}
	return runes
}

// writeMappings writes the mappings to one character and those to several as tables of their own.
func writeMappings(b *bytes.Buffer, name, what string, mappings map[rune][]rune) {
	singles, severals := map[rune][]rune{}, map[rune][]rune{}
	for r, mapping := range mappings {
		if len(mapping) == 1 {
			singles[r] = mapping
		} else {
			severals[r] = mapping
		}
	}
	fmt.Fprintf(b, "// %sSingle and %sSeveral have %s.\n\n", name, name, what)
	writeRows(b, name+"Single", singles, "")
	writeRows(b, name+"Several", severals, separator)
}

// writeRows writes a row for each run of neighboring characters, and more when the text gets long.
func writeRows(b *bytes.Buffer, name string, mappings map[rune][]rune, between string) {
	fmt.Fprintf(b, "var %s = []row{\n", name)
	first, next, text := rune(0), rune(0), ""
	end := func() {
		if text != "" {
			fmt.Fprintf(b, "{0x%04X, \"%s\"},\n", first, text)
		}
		text = ""
	}
	for _, r := range slices.Sorted(maps.Keys(mappings)) {
		part := quoted(mappings[r])
		if text == "" || r != next || len(text+between+part) > lineWidth {
			end()
			first, text = r, part
		} else {
			text += between + part
		}
		next = r + 1
	}
	end()
	b.WriteString("}\n\n")
}

// quoted returns the characters for a string literal, with those beyond ASCII as escapes.
func quoted(runes []rune) string {
	var text strings.Builder
	for _, r := range runes {
		switch {
		case r == '"' || r == '\\':
			text.WriteByte('\\')
			text.WriteRune(r)
		case r < unicode.MaxASCII:
			text.WriteRune(r)
		case r <= math.MaxUint16:
			fmt.Fprintf(&text, "\\u%04X", r)
		default:
			fmt.Fprintf(&text, "\\U%08X", r)
		}
	}
	return text.String()
}

// excluded returns the characters that are never composed.
func (g *generator) excluded() map[rune]bool {
	excluded := map[rune]bool{}
	g.records(derivedFile, func(fields []string) {
		if len(fields) == 1 || fields[1] != "Full_Composition_Exclusion" {
			return
		}
		low, high, isRange := strings.Cut(fields[0], "..")
		if !isRange {
			high = low
		}
		for r := parseRunes(low)[0]; r <= parseRunes(high)[0]; r++ {
			excluded[r] = true
		}
	})
	return excluded
}

// writeCompositions writes the primary composites by their second character.
func (g *generator) writeCompositions(b *bytes.Buffer) {
	excluded := g.excluded()
	pairs := map[rune][][2]rune{}
	for composite, mapping := range g.canonical {
		if len(mapping) == 2 && !excluded[composite] {
			pairs[mapping[1]] = append(pairs[mapping[1]], [2]rune{mapping[0], composite})
		}
	}
	b.WriteString("// compositions has, for a character, each starter before it with the primary composite of the two.\n")
	b.WriteString("var compositions = []row{\n")
	for _, second := range slices.Sorted(maps.Keys(pairs)) {
		slices.SortFunc(pairs[second], func(x, y [2]rune) int { return cmp.Compare(x[0], y[0]) })
		fmt.Fprintf(b, "{0x%04X, \"", second)
		for i, pair := range pairs[second] {
			if i > 0 && i%pairsOfLine == 0 {
				b.WriteString("\" +\n\"")
			}
			b.WriteString(quoted(pair[:]))
		}
		b.WriteString("\"},\n")
	}
	b.WriteString("}\n\n")
}

func (g *generator) writeClasses(b *bytes.Buffer) {
	b.WriteString("// combiningClasses has the characters whose Canonical_Combining_Class is not 0.\n")
	b.WriteString("var combiningClasses = []classRange{\n")
	runes := slices.Sorted(maps.Keys(g.classes))
	for i := 0; i < len(runes); {
		last := i
		for last+1 < len(runes) && runes[last+1] == runes[last]+1 && g.classes[runes[last+1]] == g.classes[runes[i]] {
			last++
		}
		fmt.Fprintf(b, "{0x%04X, 0x%04X, %d},\n", runes[i], runes[last], g.classes[runes[i]])
		i = last + 1
	}
	b.WriteString("}\n\n")
}

// uppercase returns the mappings to several characters that have no condition.
func (g *generator) uppercase() map[rune][]rune {
	mappings := map[rune][]rune{}
	g.records(casingFile, func(fields []string) {
		mapping := parseRunes(fields[upperField])
		if len(fields) == casingFields && fields[casingFields-1] == "" && len(mapping) > 1 {
			mappings[parseRunes(fields[0])[0]] = mapping
		}
	})
	return mappings
}
