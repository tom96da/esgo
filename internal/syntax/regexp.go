// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import (
	"errors"

	"github.com/tom96da/re7"
	re7es "github.com/tom96da/re7/es"

	"github.com/tom96da/esgo/internal/chars"
)

func (p *parser) validateRegExp(start Pos, pattern, flags string) {
	set, err := re7es.ParseFlags(flags)
	if flagError, ok := errors.AsType[*re7es.FlagError](err); ok {
		msg := "invalid regular expression flags " + chars.Quote(flags) + ": " + flagError.Msg
		raise(&Error{File: p.s.file, Pos: start, Msg: msg, Err: err})
	}
	err = re7.Validate(re7es.Pattern(pattern, set))
	if syntaxError, ok := errors.AsType[*re7.SyntaxError](err); ok {
		raise(&Error{File: p.s.file, Pos: start, Msg: "invalid regular expression: " + syntaxError.Msg, Err: err})
	}
}
