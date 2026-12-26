// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package syntax

import "github.com/tom96da/esgo/internal/chars"

// tokenKind is the kind of an input element that the parser sees. Punctuators and reserved words follow the order of
// the specification's lexical grammar. The words await and yield and the contextual keywords scan as identifiers, as
// the grammar decides their meaning from the context.
type tokenKind uint8

const (
	tokenEOF tokenKind = iota
	tokenIdentifier
	tokenPrivateIdentifier
	tokenNumeric
	tokenBigInt
	tokenString
	tokenNoSubstitutionTemplate
	tokenTemplateHead
	tokenTemplateMiddle
	tokenTemplateTail
	tokenRegExp

	tokenOptionalChainingPunctuator
	tokenLeftBrace
	tokenLeftParen
	tokenRightParen
	tokenLeftBracket
	tokenRightBracket
	tokenDot
	tokenEllipsis
	tokenSemicolon
	tokenComma
	tokenLess
	tokenGreater
	tokenLessEqual
	tokenGreaterEqual
	tokenEqual
	tokenNotEqual
	tokenStrictEqual
	tokenStrictNotEqual
	tokenPlus
	tokenMinus
	tokenStar
	tokenPercent
	tokenStarStar
	tokenPlusPlus
	tokenMinusMinus
	tokenShiftLeft
	tokenShiftRight
	tokenUnsignedShiftRight
	tokenAmpersand
	tokenBar
	tokenCaret
	tokenBang
	tokenTilde
	tokenAmpersandAmpersand
	tokenBarBar
	tokenQuestionQuestion
	tokenQuestion
	tokenColon
	tokenAssign
	tokenPlusAssign
	tokenMinusAssign
	tokenStarAssign
	tokenPercentAssign
	tokenStarStarAssign
	tokenShiftLeftAssign
	tokenShiftRightAssign
	tokenUnsignedShiftRightAssign
	tokenAmpersandAssign
	tokenBarAssign
	tokenCaretAssign
	tokenAmpersandAmpersandAssign
	tokenBarBarAssign
	tokenQuestionQuestionAssign
	tokenArrow
	tokenSlash
	tokenSlashAssign
	tokenRightBrace

	tokenBreak
	tokenCase
	tokenCatch
	tokenClass
	tokenConst
	tokenContinue
	tokenDebugger
	tokenDefault
	tokenDelete
	tokenDo
	tokenElse
	tokenEnum
	tokenExport
	tokenExtends
	tokenFalse
	tokenFinally
	tokenFor
	tokenFunction
	tokenIf
	tokenImport
	tokenIn
	tokenInstanceof
	tokenNew
	tokenNull
	tokenReturn
	tokenSuper
	tokenSwitch
	tokenThis
	tokenThrow
	tokenTrue
	tokenTry
	tokenTypeof
	tokenVar
	tokenVoid
	tokenWhile
	tokenWith

	tokenKindCount
)

const (
	firstReservedWord = tokenBreak
	lastReservedWord  = tokenWith
)

//nolint:gochecknoglobals // a fixed table of the reserved words, read by the scanner and the error messages
var reservedWords = [...]string{
	"break", "case", "catch", "class", "const", "continue", "debugger", "default", "delete", "do", "else", "enum",
	"export", "extends", "false", "finally", "for", "function", "if", "import", "in", "instanceof", "new", "null",
	"return", "super", "switch", "this", "throw", "true", "try", "typeof", "var", "void", "while", "with",
}

//nolint:gochecknoglobals // a fixed table, built once, that the scanner reads for every identifier
var reservedWordKinds = func() map[string]tokenKind {
	kinds := make(map[string]tokenKind, len(reservedWords))
	for i, word := range reservedWords {
		kinds[word] = firstReservedWord + tokenKind(i)
	}
	return kinds
}()

func (k tokenKind) isReservedWord() bool { return firstReservedWord <= k && k <= lastReservedWord }

// isIdentifierName reports whether a token of kind k is an IdentifierName, as a property name is.
func (k tokenKind) isIdentifierName() bool { return k == tokenIdentifier || k.isReservedWord() }

// isStrictReservedWord reports a word that strict mode code reserves besides yield, which the context decides.
func isStrictReservedWord(s string) bool {
	switch s {
	case "implements", "interface", "let", "package", "private", "protected", "public", "static", "yield":
		return true
	}
	return false
}

// tokenFlags record how a token was written.
type tokenFlags uint8

const (
	flagEscaped     tokenFlags = 1 << iota // An identifier or a reserved word written with a Unicode escape.
	flagLegacyOctal                        // A LegacyOctalIntegerLiteral or a NonOctalDecimalIntegerLiteral.
	flagOctalEscape                        // A string with a LegacyOctalEscapeSequence or NonOctalDecimalEscapeSequence.
	flagNotEscape                          // A template with a NotEscapeSequence, whose cooked value is undefined.
)

// token is a scanned input element.
type token struct {
	kind    tokenKind
	flags   tokenFlags
	newline bool // A LineTerminator precedes the token.
	start   Pos
	end     Pos
	// The StringValue of an identifier or a private identifier without its #, the SV of a string, the TV of a
	// template part, or the body of a regular expression. A string or a template value is WTF-8.
	value       string
	regExpFlags string
	notEscapeAt Pos // Where the first NotEscapeSequence of a template part starts.
}

func (t *token) escaped() bool { return t.flags&flagEscaped != 0 }

// isWord reports whether t is the identifier w written without escapes, as a contextual keyword must be.
func (t *token) isWord(w string) bool {
	return t.kind == tokenIdentifier && t.value == w && !t.escaped()
}

// precedence is the binding power of a binary operator, from loosest to tightest.
type precedence uint8

const (
	precedenceNone precedence = iota
	precedenceCoalesce
	precedenceLogicalOr
	precedenceLogicalAnd
	precedenceBitwiseOr
	precedenceBitwiseXor
	precedenceBitwiseAnd
	precedenceEquality
	precedenceRelational
	precedenceShift
	precedenceAdditive
	precedenceMultiplicative
	precedenceExponentiation
)

// binaryOperator is what a token means between two operands.
type binaryOperator struct {
	precedence precedence
	logical    bool
	binary     BinaryOp
	logicalOp  LogicalOp
}

//nolint:gochecknoglobals // a fixed table of the binary operators, read for every operator the parser meets
var binaryOperators = [tokenKindCount]binaryOperator{
	tokenQuestionQuestion:   {precedence: precedenceCoalesce, logical: true, logicalOp: LogicalCoalesce},
	tokenBarBar:             {precedence: precedenceLogicalOr, logical: true, logicalOp: LogicalOr},
	tokenAmpersandAmpersand: {precedence: precedenceLogicalAnd, logical: true, logicalOp: LogicalAnd},
	tokenBar:                {precedence: precedenceBitwiseOr, binary: BinaryBitOr},
	tokenCaret:              {precedence: precedenceBitwiseXor, binary: BinaryBitXor},
	tokenAmpersand:          {precedence: precedenceBitwiseAnd, binary: BinaryBitAnd},
	tokenEqual:              {precedence: precedenceEquality, binary: BinaryEq},
	tokenNotEqual:           {precedence: precedenceEquality, binary: BinaryNe},
	tokenStrictEqual:        {precedence: precedenceEquality, binary: BinaryStrictEq},
	tokenStrictNotEqual:     {precedence: precedenceEquality, binary: BinaryStrictNe},
	tokenLess:               {precedence: precedenceRelational, binary: BinaryLt},
	tokenGreater:            {precedence: precedenceRelational, binary: BinaryGt},
	tokenLessEqual:          {precedence: precedenceRelational, binary: BinaryLe},
	tokenGreaterEqual:       {precedence: precedenceRelational, binary: BinaryGe},
	tokenInstanceof:         {precedence: precedenceRelational, binary: BinaryInstanceof},
	tokenIn:                 {precedence: precedenceRelational, binary: BinaryIn},
	tokenShiftLeft:          {precedence: precedenceShift, binary: BinaryShl},
	tokenShiftRight:         {precedence: precedenceShift, binary: BinaryShr},
	tokenUnsignedShiftRight: {precedence: precedenceShift, binary: BinaryUShr},
	tokenPlus:               {precedence: precedenceAdditive, binary: BinaryAdd},
	tokenMinus:              {precedence: precedenceAdditive, binary: BinarySub},
	tokenStar:               {precedence: precedenceMultiplicative, binary: BinaryMul},
	tokenSlash:              {precedence: precedenceMultiplicative, binary: BinaryDiv},
	tokenPercent:            {precedence: precedenceMultiplicative, binary: BinaryRemainder},
	tokenStarStar:           {precedence: precedenceExponentiation, binary: BinaryExp},
}

// assignOperator is what an AssignmentOperator, a LogicalAssignmentOperator or = means.
type assignOperator struct {
	ok     bool
	op     AssignOp
	binary BinaryOp
}

//nolint:gochecknoglobals // a fixed table of the assignment operators, read after every operand
var assignOperators = [tokenKindCount]assignOperator{
	tokenAssign:                   {ok: true, op: AssignSet},
	tokenStarAssign:               {ok: true, op: AssignCompound, binary: BinaryMul},
	tokenSlashAssign:              {ok: true, op: AssignCompound, binary: BinaryDiv},
	tokenPercentAssign:            {ok: true, op: AssignCompound, binary: BinaryRemainder},
	tokenPlusAssign:               {ok: true, op: AssignCompound, binary: BinaryAdd},
	tokenMinusAssign:              {ok: true, op: AssignCompound, binary: BinarySub},
	tokenShiftLeftAssign:          {ok: true, op: AssignCompound, binary: BinaryShl},
	tokenShiftRightAssign:         {ok: true, op: AssignCompound, binary: BinaryShr},
	tokenUnsignedShiftRightAssign: {ok: true, op: AssignCompound, binary: BinaryUShr},
	tokenAmpersandAssign:          {ok: true, op: AssignCompound, binary: BinaryBitAnd},
	tokenCaretAssign:              {ok: true, op: AssignCompound, binary: BinaryBitXor},
	tokenBarAssign:                {ok: true, op: AssignCompound, binary: BinaryBitOr},
	tokenStarStarAssign:           {ok: true, op: AssignCompound, binary: BinaryExp},
	tokenAmpersandAmpersandAssign: {ok: true, op: AssignAnd},
	tokenBarBarAssign:             {ok: true, op: AssignOr},
	tokenQuestionQuestionAssign:   {ok: true, op: AssignCoalesce},
}

func (k tokenKind) isAssign() bool { return assignOperators[k].ok }

//nolint:gochecknoglobals // a table that nothing writes to
var punctuatorTexts = [tokenKindCount]string{
	tokenOptionalChainingPunctuator: "?.", tokenLeftBrace: "{", tokenLeftParen: "(", tokenRightParen: ")",
	tokenLeftBracket: "[", tokenRightBracket: "]", tokenDot: ".", tokenEllipsis: "...", tokenSemicolon: ";",
	tokenComma: ",", tokenColon: ":", tokenArrow: "=>", tokenRightBrace: "}", tokenAssign: "=",
}

// describe names a token kind in an error message.
func (k tokenKind) describe() string {
	switch {
	case k.isReservedWord():
		return chars.Quote(reservedWords[k-firstReservedWord])
	case punctuatorTexts[k] != "":
		return chars.Quote(punctuatorTexts[k])
	case k == tokenIdentifier:
		return "an identifier"
	case k == tokenString:
		return "a string"
	case k == tokenEOF:
		return "the end of input"
	}
	return "a token"
}

// The words that the grammar gives a meaning in some contexts.
const (
	wordAsync     = "async"
	wordAwait     = "await"
	wordYield     = "yield"
	wordLet       = "let"
	wordArguments = "arguments"
	wordEval      = "eval"
	wordDefault   = "default"
)

// isEvalOrArguments reports a name that strict mode code may neither bind nor assign.
func isEvalOrArguments(name string) bool { return name == wordEval || name == wordArguments }
