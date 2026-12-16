package goscript

// ValueType describes the values a host field holds, a host function takes
// or returns, or a host range loop yields, for the compiler's type checks
// (see [Field.Type], [Signature], [Type.RangeKey]). It changes nothing at
// run time.
//
// The zero ValueType is any: the compiler checks nothing about the value.
// Kind names a language type (KindInt, KindFloat, KindBool, KindString,
// KindList, KindDict, KindFunc); Host names a host type, and then Kind is
// ignored.
type ValueType struct {
	Kind Kind
	Host *Type
}

// HostValueType returns the ValueType of the values of host type t.
func HostValueType(t *Type) ValueType { return ValueType{Kind: KindHost, Host: t} }

// Signature describes a host function or method for the compiler's checks:
// the types of its parameters and results. With Variadic, the last entry of
// Params is the type of every extra argument. A method's receiver is not in
// Params. A host function without a Signature is not checked: it takes and
// returns anything.
type Signature struct {
	Params   []ValueType
	Variadic bool
	Results  []ValueType
}
