// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package ir

import "slices"

// Op names an abstract operation that the IR calls.
type Op uint8

const (
	OpMakeReference Op = iota
	OpGetValue
	OpPutValue
	OpToString
	OpToObject
	OpToPropertyKey
	OpRequireObjectCoercible
	OpCopyDataProperties
	OpPrivateFieldAdd
	OpDefineField
	OpGetAsyncIterator
	OpGetIterator
	OpIteratorCallNext
	OpIteratorComplete
	OpIteratorValue
	OpIteratorStepValue
	OpCheckObject
	OpIteratorClose
	OpIteratorCloseOnThrow
	OpIteratorReturnMethod
	OpIteratorToList
	OpAddDisposableResource
	OpDisposeCall
	OpDisposeHasMethod
	OpDisposeIsAsync
	OpDisposeNext
	OpDisposeResources
	OpSuppressError
	OpIteratorToArray
	OpNewDisposableResourceStack
	OpSetFunctionName
	OpGetTemplateObject
	OpSubstitutionTemplate
	OpCallThisValue
	OpGetSuperConstructor
	OpIsUndefinedOrNull
	OpImportCall
	OpImportMeta
	OpPrivateIn
	OpForInNext
	OpForInStart
	OpClassHeritage
	OpAnnexBDefinable
	OpRegExpCreate
	OpDebugger
	OpIteratorDone
	OpIteratorObject
	OpThrowError
	OpCreateUnmappedArgumentsObject
	opCount
)

// ArgKind constrains an argument of an operation.
type ArgKind uint8

const (
	ArgAny      ArgKind = iota // Any expression.
	ArgLitStr                  // A string literal.
	ArgLitNum                  // A number literal.
	ArgPrivate                 // An Ident of a private name binding.
	ArgInternal                // An Ident of a temporary that holds an internal value.
	ArgRef                     // An Ident, Member, SuperMember or PrivateMember, evaluated as a reference.
)

// ResultKind is what an operation gives.
type ResultKind uint8

const (
	ResultValue     ResultKind = iota // Any value.
	ResultBool                        // A boolean value.
	ResultUndefined                   // Always undefined.
	ResultInternal                    // An internal value, which must be assigned to a temporary.
	ResultNever                       // It always throws.
)

// OpInfo has the kinds of the leading arguments in Args, the rest being ArgAny, and MaxArgs -1 for no bound.
type OpInfo struct {
	Name    string
	MinArgs int
	MaxArgs int
	Args    []ArgKind
	Result  ResultKind
	Spec    string // The id of the defining section, empty when none defines it.
}

// Info returns a copy, so that no caller changes the table.
func (op Op) Info() OpInfo {
	info := opTable[op]
	info.Args = slices.Clone(info.Args)
	return info
}

const (
	specIteratorClose    = "sec-iteratorclose"
	specDisposeResources = "sec-disposeresources"
)

//nolint:gochecknoglobals // a fixed table, which nothing changes after it is built
var opTable = [opCount]OpInfo{
	OpMakeReference: {
		"MakeReference", 1, 1, []ArgKind{ArgRef}, ResultInternal, "sec-reference-record-specification-type",
	},
	OpGetValue: {
		"GetValue", 1, 1, []ArgKind{ArgInternal}, ResultValue, "sec-getvalue",
	},
	OpPutValue: {
		"PutValue", 2, 2, []ArgKind{ArgInternal}, ResultUndefined, "sec-putvalue",
	},
	OpToString: {
		"ToString", 1, 1, nil, ResultValue, "sec-tostring",
	},
	OpToObject: {
		"ToObject", 1, 1, nil, ResultValue, "sec-toobject",
	},
	OpToPropertyKey: {
		"ToPropertyKey", 1, 1, nil, ResultValue, "sec-topropertykey",
	},
	OpRequireObjectCoercible: {
		"RequireObjectCoercible", 1, 1, nil, ResultValue, "sec-requireobjectcoercible",
	},
	OpCopyDataProperties: {
		"CopyDataProperties", 2, -1, nil, ResultValue, "sec-copydataproperties",
	},
	OpPrivateFieldAdd: {
		"PrivateFieldAdd", 3, 3, []ArgKind{ArgAny, ArgPrivate}, ResultUndefined, "sec-privatefieldadd",
	},
	OpDefineField: {
		"DefineField", 3, 3, nil, ResultUndefined, "sec-definefield",
	},
	OpGetAsyncIterator: {
		"GetAsyncIterator", 1, 1, nil, ResultInternal, "sec-getiterator",
	},
	OpGetIterator: {
		"GetIterator", 1, 1, nil, ResultInternal, "sec-getiterator",
	},
	OpIteratorCallNext: {
		"IteratorCallNext", 1, 2, []ArgKind{ArgInternal}, ResultValue, "sec-iteratornext",
	},
	OpIteratorComplete: {
		"IteratorComplete", 1, 1, nil, ResultBool, "sec-iteratorcomplete",
	},
	OpIteratorValue: {
		"IteratorValue", 1, 1, nil, ResultValue, "sec-iteratorvalue",
	},
	OpIteratorStepValue: {
		"IteratorStepValue", 1, 1, []ArgKind{ArgInternal}, ResultValue, "sec-iteratorstepvalue",
	},
	OpCheckObject: {
		"CheckObject", 1, 1, nil, ResultValue, specIteratorClose,
	},
	OpIteratorClose: {
		"IteratorClose", 1, 1, []ArgKind{ArgInternal}, ResultUndefined, specIteratorClose,
	},
	OpIteratorCloseOnThrow: {
		"IteratorCloseOnThrow", 1, 1, []ArgKind{ArgInternal}, ResultUndefined, specIteratorClose,
	},
	OpIteratorReturnMethod: {
		"IteratorReturnMethod", 1, 1, []ArgKind{ArgInternal}, ResultValue, "sec-asynciteratorclose",
	},
	OpIteratorToList: {
		"IteratorToList", 1, 1, []ArgKind{ArgInternal}, ResultInternal, "sec-iteratortolist",
	},
	OpAddDisposableResource: {
		"AddDisposableResource", 3, 3,
		[]ArgKind{ArgInternal, ArgAny, ArgLitStr},
		ResultUndefined,
		"sec-adddisposableresource",
	},
	OpDisposeCall: {
		"DisposeCall", 1, 1, []ArgKind{ArgInternal}, ResultValue, specDisposeResources,
	},
	OpDisposeHasMethod: {
		"DisposeHasMethod", 1, 1, []ArgKind{ArgInternal}, ResultBool, specDisposeResources,
	},
	OpDisposeIsAsync: {
		"DisposeIsAsync", 1, 1, []ArgKind{ArgInternal}, ResultBool, specDisposeResources,
	},
	OpDisposeNext: {
		"DisposeNext", 1, 1, []ArgKind{ArgInternal}, ResultInternal, specDisposeResources,
	},
	OpDisposeResources: {
		"DisposeResources", 3, 3, []ArgKind{ArgInternal}, ResultUndefined, specDisposeResources,
	},
	OpSuppressError: {
		"SuppressError", 3, 3, nil, ResultValue, specDisposeResources,
	},
	OpIteratorToArray: {
		"IteratorToArray", 1, 1, []ArgKind{ArgInternal}, ResultValue, "sec-runtime-semantics-iteratorbindinginitialization",
	},
	OpNewDisposableResourceStack: {
		"NewDisposableResourceStack", 0, 0, nil, ResultInternal, "sec-declarative-environment-records",
	},
	OpSetFunctionName: {
		"SetFunctionName", 2, 3, []ArgKind{ArgAny, ArgAny, ArgLitStr}, ResultValue, "sec-setfunctionname",
	},
	OpGetTemplateObject: {
		"GetTemplateObject", 1, 1, []ArgKind{ArgLitNum}, ResultValue, "sec-gettemplateobject",
	},
	OpSubstitutionTemplate: {
		"SubstitutionTemplate", 3, -1, nil, ResultValue, "sec-template-literals-runtime-semantics-evaluation",
	},
	OpCallThisValue: {
		"CallThisValue", 1, 1, []ArgKind{ArgInternal}, ResultValue, "sec-evaluatecall",
	},
	OpGetSuperConstructor: {
		"GetSuperConstructor", 1, 1, nil, ResultValue, "sec-getsuperconstructor",
	},
	OpIsUndefinedOrNull: {
		"IsUndefinedOrNull", 1, 1, nil, ResultBool, "sec-optional-chaining-chain-evaluation",
	},
	OpImportCall: {
		"ImportCall", 1, 3, []ArgKind{ArgAny, ArgAny, ArgLitStr}, ResultValue, "sec-import-calls",
	},
	OpImportMeta: {
		"ImportMeta", 0, 0, nil, ResultValue, "sec-meta-properties-runtime-semantics-evaluation",
	},
	OpPrivateIn: {
		"PrivateIn", 2, 2, []ArgKind{ArgPrivate}, ResultBool, "sec-relational-operators-runtime-semantics-evaluation",
	},
	OpForInNext: {
		"ForInNext", 1, 1, []ArgKind{ArgInternal}, ResultValue, "sec-enumerate-object-properties",
	},
	OpForInStart: {
		"ForInStart", 1, 1, nil, ResultInternal, "sec-enumerate-object-properties",
	},
	OpClassHeritage: {
		"ClassHeritage", 1, 1, nil, ResultInternal, "sec-runtime-semantics-classdefinitionevaluation",
	},
	OpAnnexBDefinable: {
		"AnnexBDefinable", 1, 1, []ArgKind{ArgLitStr}, ResultBool, "sec-globaldeclarationinstantiation",
	},
	OpRegExpCreate: {
		"RegExpCreate", 2, 2, []ArgKind{ArgLitStr, ArgLitStr}, ResultValue, "sec-regexpcreate",
	},
	OpDebugger: {
		"Debugger", 0, 0, nil, ResultUndefined, "",
	},
	OpIteratorDone: {
		"IteratorDone", 1, 1, []ArgKind{ArgInternal}, ResultBool, "",
	},
	OpIteratorObject: {
		"IteratorObject", 1, 1, []ArgKind{ArgInternal}, ResultValue, "",
	},
	OpThrowError: {
		"ThrowError", 2, 2, []ArgKind{ArgLitStr, ArgLitStr}, ResultNever, "",
	},
	OpCreateUnmappedArgumentsObject: {
		"CreateUnmappedArgumentsObject", 0, 0, nil, ResultValue, "sec-createunmappedargumentsobject",
	},
}
