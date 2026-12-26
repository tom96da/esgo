// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import (
	"encoding/base64"
	"encoding/hex"

	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/value"
)

// Uint8Array Objects (23.3).

var (
	keyAlphabet          = value.KeyFromGo("alphabet")
	keyLastChunkHandling = value.KeyFromGo("lastChunkHandling")
	keyOmitPadding       = value.KeyFromGo("omitPadding")
	keyRead              = value.KeyFromGo("read")
	keyWritten           = value.KeyFromGo("written")
)

// uint8Array is the Uint8Array that a method of Uint8Array.prototype is called on.
type uint8ArrayPrototype struct{ typedArrayPrototype }

// asUint8ArrayPrototype is ValidateUint8Array, and returns false where that throws.
func asUint8ArrayPrototype(a *es.Agent, v value.Value) (uint8ArrayPrototype, bool) {
	ta, ok := es.AsTypedArray(a, v)
	return uint8ArrayPrototype{typedArrayPrototype{ta}}, ok && ta.ElementType() == es.Uint8
}

var uint8ArrayMethods = es.Methods[uint8ArrayPrototype]{
	This: asUint8ArrayPrototype,
	What: "a Uint8Array",
	Properties: []es.Property[uint8ArrayPrototype]{
		{Name: "setFromBase64", Length: 1, Method: uint8ArrayPrototype.setFromBase64},
		{Name: "setFromHex", Length: 1, Method: uint8ArrayPrototype.setFromHex},
		{Name: "toBase64", Method: uint8ArrayPrototype.toBase64},
		{Name: "toHex", Method: uint8ArrayPrototype.toHex},
	},
}

func (typedArrayConstructor) fromBase64(a *es.Agent, args []value.Value) value.Value {
	text := encodedText(a, args, "Uint8Array.fromBase64")
	url, handling := base64Options(a, args, "Uint8Array.fromBase64")
	const bytesOfChunk = 3
	into := es.CreateByteDataBlock(a, float64((text.Len()/digitsOfChunk+1)*bytesOfChunk))
	result := fromBase64(a, text, url, handling, into[:0])
	return result.newUint8Array(a)
}

func (typedArrayConstructor) fromHex(a *es.Agent, args []value.Value) value.Value {
	text := encodedText(a, args, "Uint8Array.fromHex")
	result := fromHex(a, text, es.CreateByteDataBlock(a, float64(text.Len()/hexOfByte))[:0])
	return result.newUint8Array(a)
}

// encodedText returns the first argument, and throws TypeError when it is no string.
func encodedText(a *es.Agent, args []value.Value, name string) value.String {
	text := es.Argument(args, 0)
	if !text.IsString() {
		a.ThrowTypeError(es.NotA("the string of "+name, text, "a string"))
	}
	return text.Str()
}

// base64Options returns whether the alphabet is base64url and the handling of the last chunk, from the second argument.
func base64Options(a *es.Agent, args []value.Value, name string) (bool, lastChunkHandling) {
	options := es.GetOptionsObject(a, es.Argument(args, 1), name)
	url := alphabetOption(a, options, name)
	handling := es.GetStringOption(a, options, keyLastChunkHandling,
		[]string{string(lastChunkLoose), string(lastChunkStrict), string(lastChunkStopBeforePartial)}, name)
	return url, lastChunkHandling(handling)
}

// alphabetOption reports whether the alphabet is base64url.
func alphabetOption(a *es.Agent, options *es.Object, name string) bool {
	return es.GetStringOption(a, options, keyAlphabet, []string{"base64", "base64url"}, name) == "base64url"
}

func (ta uint8ArrayPrototype) setFromBase64(a *es.Agent, args []value.Value) value.Value {
	text := encodedText(a, args, "Uint8Array.prototype.setFromBase64")
	url, handling := base64Options(a, args, "Uint8Array.prototype.setFromBase64")
	ta.validateTypedArrayBounds(a)
	elements, _ := ta.Elements()
	result := fromBase64(a, text, url, handling, elements[:0:len(elements)])
	return result.readAndWritten(a)
}

func (ta uint8ArrayPrototype) setFromHex(a *es.Agent, args []value.Value) value.Value {
	text := encodedText(a, args, "Uint8Array.prototype.setFromHex")
	ta.validateTypedArrayBounds(a)
	elements, _ := ta.Elements()
	result := fromHex(a, text, elements[:0:len(elements)])
	return result.readAndWritten(a)
}

func (ta uint8ArrayPrototype) toBase64(a *es.Agent, args []value.Value) value.Value {
	options := es.GetOptionsObject(a, es.Argument(args, 0), "Uint8Array.prototype.toBase64")
	encoding := base64.StdEncoding
	if alphabetOption(a, options, "Uint8Array.prototype.toBase64") {
		encoding = base64.URLEncoding
	}
	if es.ToBoolean(options.Get(a, keyOmitPadding, options.Value())) {
		encoding = encoding.WithPadding(base64.NoPadding)
	}
	return ta.toText(a, encoding.EncodedLen, encoding.Encode)
}

func (ta uint8ArrayPrototype) toHex(a *es.Agent, _ []value.Value) value.Value {
	return ta.toText(a, hex.EncodedLen, func(text, elements []byte) { hex.Encode(text, elements) })
}

// toText returns the string of length characters that encoder writes for the elements.
func (ta uint8ArrayPrototype) toText(
	a *es.Agent, length func(n int) int, encoder func(text, elements []byte),
) value.Value {
	ta.validateTypedArrayBounds(a)
	elements, _ := ta.Elements()
	n := length(len(elements))
	if n > value.MaxLength {
		es.ThrowInvalidStringLength(a)
	}
	text := make([]byte, n)
	encoder(text, elements)
	s, _ := value.FromLatin1(text)
	return s.Value()
}

// decodedBytes is the record that FromBase64 and FromHex return.
type decodedBytes struct {
	read  int
	bytes []byte
	err   string // The message of the SyntaxError, or empty.
}

// newUint8Array is the part of Uint8Array.fromBase64 and Uint8Array.fromHex after the decoding.
func (d *decodedBytes) newUint8Array(a *es.Agent) value.Value {
	d.throwError(a)
	proto := a.Realm().Intrinsic(es.Uint8ArrayPrototype)
	return es.NewTypedArray(a, proto, es.Uint8, es.NewArrayBuffer(a, d.bytes), 0, len(d.bytes)).Value()
}

// readAndWritten is the part of the methods that decode into a Uint8Array after the decoding, which has stored the
// bytes before an error too.
func (d *decodedBytes) readAndWritten(a *es.Agent) value.Value {
	d.throwError(a)
	obj := es.OrdinaryObjectCreate(a, a.Realm().Intrinsic(es.ObjectPrototype))
	es.CreateDataPropertyOrThrow(a, obj, keyRead, value.Number(float64(d.read)))
	es.CreateDataPropertyOrThrow(a, obj, keyWritten, value.Number(float64(len(d.bytes))))
	return obj.Value()
}

func (d *decodedBytes) throwError(a *es.Agent) {
	if d.err != "" {
		a.ThrowSyntaxError(d.err)
	}
}

type lastChunkHandling string

const (
	lastChunkLoose             lastChunkHandling = "loose"
	lastChunkStrict            lastChunkHandling = "strict"
	lastChunkStopBeforePartial lastChunkHandling = "stop-before-partial"
)

type base64Decoder[T byte | uint16] struct {
	decodedBytes

	text     []T
	index    int
	url      bool
	handling lastChunkHandling
}

const (
	digitsOfChunk = 4
	bitsOfDigit   = 6
)

// skipASCIIWhitespace is SkipAsciiWhitespace.
func (d *base64Decoder[T]) skipASCIIWhitespace() {
	for ; d.index < len(d.text); d.index++ {
		switch d.text[d.index] {
		case '\t', '\n', '\f', '\r', ' ':
		default:
			return
		}
	}
}

// decodeFinalBase64Chunk takes a chunk of length digits, of which one alone gives no byte.
func (d *base64Decoder[T]) decodeFinalBase64Chunk(bits uint32, length int) {
	if length < 2 {
		d.err = "the last chunk of the base64 string is incomplete"
		return
	}
	bits <<= bitsOfDigit * (digitsOfChunk - length)
	count := length - 1
	if extra := bits << (8 * (count + 1)); d.handling == lastChunkStrict && extra != 0 {
		d.err = "the last digit of the base64 string has bits that are not used"
		return
	}
	last := [2]byte{byte(bits >> 16), byte(bits >> 8)} //nolint:gosec // a chunk has 24 bits
	d.bytes = append(d.bytes, last[:count]...)
	d.read = len(d.text)
}

// fromBase64 adds the bytes to the empty into, up to its capacity.
func fromBase64(a *es.Agent, text value.String, url bool, handling lastChunkHandling, into []byte) decodedBytes {
	if cap(into) == 0 {
		return decodedBytes{bytes: into}
	}
	if units, ok := text.Latin1(); ok {
		decoder := base64Decoder[byte]{text: units, url: url, handling: handling, decodedBytes: decodedBytes{bytes: into}}
		decoder.run(a)
		return decoder.decodedBytes
	}
	decoder := base64Decoder[uint16]{
		text: sharedUTF16(text), url: url, handling: handling, decodedBytes: decodedBytes{bytes: into},
	}
	decoder.run(a)
	return decoder.decodedBytes
}

func (d *base64Decoder[T]) run(a *es.Agent) {
	for d.chunk() && len(d.bytes) < cap(d.bytes) {
		a.Safepoint()
	}
}

// chunk decodes the next four digits. It reports false at the end, also when that is an error or a lack of room for the
// bytes.
func (d *base64Decoder[T]) chunk() bool {
	bits := uint32(0)
	for length := range digitsOfChunk {
		d.skipASCIIWhitespace()
		if d.index == len(d.text) {
			d.endWithoutPadding(bits, length)
			return false
		}
		unit := d.text[d.index]
		d.index++
		if unit == '=' {
			d.endWithPadding(bits, length)
			return false
		}
		digit, ok := base64Digit(uint16(unit), d.url)
		if !ok {
			d.err = "the string has a character that is not in the base64 alphabet"
			return false
		}
		if remaining := cap(d.bytes) - len(d.bytes); remaining < 3 && length == remaining+1 {
			return false // The chunk has more bytes than there is room for.
		}
		bits = bits<<bitsOfDigit | digit
	}
	d.bytes = append(d.bytes, byte(bits>>16), byte(bits>>8), byte(bits))
	d.read = d.index
	return true
}

// base64Digit returns the value of a digit, and false when unit is none.
func base64Digit(unit uint16, url bool) (uint32, bool) {
	const lower, digits, plus, slash = 26, 52, 62, 63
	switch {
	case unit >= 'A' && unit <= 'Z':
		return uint32(unit - 'A'), true
	case unit >= 'a' && unit <= 'z':
		return uint32(unit-'a') + lower, true
	case unit >= '0' && unit <= '9':
		return uint32(unit-'0') + digits, true
	case unit == '+' && !url, unit == '-' && url:
		return plus, true
	case unit == '/' && !url, unit == '_' && url:
		return slash, true
	}
	return 0, false
}

// endWithoutPadding ends the decoding where the text ends after length digits of a chunk.
func (d *base64Decoder[T]) endWithoutPadding(bits uint32, length int) {
	switch {
	case length == 0:
		d.read = len(d.text)
	case d.handling == lastChunkStopBeforePartial:
	case d.handling == lastChunkStrict:
		d.err = "the base64 string lacks its padding"
	default:
		d.decodeFinalBase64Chunk(bits, length)
	}
}

// endWithPadding ends the decoding at a padding character after length digits of a chunk.
func (d *base64Decoder[T]) endWithPadding(bits uint32, length int) {
	d.skipASCIIWhitespace()
	if length == 2 && d.index == len(d.text) {
		if d.handling != lastChunkStopBeforePartial {
			d.err = "the base64 string lacks a part of its padding"
		}
		return
	}
	if length == 2 && d.text[d.index] == '=' {
		d.index++
		d.skipASCIIWhitespace()
	}
	if length >= 2 && d.index < len(d.text) {
		d.err = "the base64 string goes on after its padding"
		return
	}
	d.decodeFinalBase64Chunk(bits, length)
}

const hexOfByte = 2 // The digits that stand for a byte.

// fromHex adds the bytes to the empty into, up to its capacity.
func fromHex(a *es.Agent, text value.String, into []byte) decodedBytes {
	result := decodedBytes{bytes: into}
	if text.Len()%hexOfByte != 0 {
		result.err = "the length of a hexadecimal string must be even"
		return result
	}
	for result.read < text.Len() && len(result.bytes) < cap(result.bytes) {
		a.Safepoint()
		octet, ok := parseHexOctet(text, result.read)
		if !ok {
			result.err = "the string has a character that is not a hexadecimal digit"
			return result
		}
		result.bytes = append(result.bytes, octet)
		result.read += hexOfByte
	}
	return result
}
