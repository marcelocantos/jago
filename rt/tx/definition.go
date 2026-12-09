// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package tx

import (
	"github.com/marcelocantos/jago/rt/java"
)

// Propagation behaviours (TransactionDefinition.PROPAGATION_*).
const (
	PropagationRequired     int32 = 0
	PropagationSupports     int32 = 1
	PropagationMandatory    int32 = 2
	PropagationRequiresNew  int32 = 3
	PropagationNotSupported int32 = 4
	PropagationNever        int32 = 5
	PropagationNested       int32 = 6
)

// Isolation levels (TransactionDefinition.ISOLATION_*).
const (
	IsolationDefault         int32 = -1
	IsolationReadUncommitted int32 = 1
	IsolationReadCommitted   int32 = 2
	IsolationRepeatableRead  int32 = 4
	IsolationSerializable    int32 = 8
)

// TimeoutDefault is TransactionDefinition.TIMEOUT_DEFAULT: no timeout
// of the transaction's own.
const TimeoutDefault int32 = -1

// Definition is DefaultTransactionDefinition: the attributes a
// transaction is asked for.
type Definition struct {
	java.Object
	propagation int32
	isolation   int32
	timeout     int32
	readOnly    bool
	name        string
}

var definitionClass = class("org.springframework.transaction.support.DefaultTransactionDefinition")

func (d *Definition) As_DefaultTransactionDefinition() *Definition { return d }
func (d *Definition) Class_() *java.Class                          { return definitionClass }

// NewDefinition is new DefaultTransactionDefinition(): REQUIRED,
// default isolation, no timeout, read-write, no name.
func NewDefinition() *Definition {
	d := &Definition{}
	d.SetSelf(d)
	d.Init()
	return d
}

// Init is the no-argument constructor, for a type that embeds
// Definition.
func (d *Definition) Init() {
	d.propagation = PropagationRequired
	d.isolation = IsolationDefault
	d.timeout = TimeoutDefault
	d.name = java.NullString
}

// NewDefinitionWithPropagation is new
// DefaultTransactionDefinition(propagationBehavior).
func NewDefinitionWithPropagation(propagation int32) *Definition {
	d := NewDefinition()
	d.SetPropagationBehavior(propagation)
	return d
}

// NewDefinitionCopy is new DefaultTransactionDefinition(other).
func NewDefinitionCopy(other *Definition) *Definition {
	d := NewDefinition()
	d.propagation, d.isolation, d.timeout, d.readOnly, d.name = other.propagation, other.isolation, other.timeout, other.readOnly, other.name
	return d
}

// SetPropagationBehavior is setPropagationBehavior.
func (d *Definition) SetPropagationBehavior(p int32) {
	if p < PropagationRequired || p > PropagationNested {
		panic(java.Throw(java.NewIllegalArgumentException("Only values of propagation constants allowed"), ""))
	}
	d.propagation = p
}

// GetPropagationBehavior is getPropagationBehavior.
func (d *Definition) GetPropagationBehavior() int32 { return d.propagation }

// SetIsolationLevel is setIsolationLevel.
func (d *Definition) SetIsolationLevel(level int32) {
	switch level {
	case IsolationDefault, IsolationReadUncommitted, IsolationReadCommitted, IsolationRepeatableRead, IsolationSerializable:
	default:
		panic(java.Throw(java.NewIllegalArgumentException("Only values of isolation constants allowed"), ""))
	}
	d.isolation = level
}

// GetIsolationLevel is getIsolationLevel.
func (d *Definition) GetIsolationLevel() int32 { return d.isolation }

// SetTimeout is setTimeout, in seconds.
func (d *Definition) SetTimeout(seconds int32) {
	if seconds < TimeoutDefault {
		panic(java.Throw(java.NewIllegalArgumentException("Timeout must be a non-negative integer or TIMEOUT_DEFAULT"), ""))
	}
	d.timeout = seconds
}

// GetTimeout is getTimeout.
func (d *Definition) GetTimeout() int32 { return d.timeout }

// SetReadOnly is setReadOnly.
func (d *Definition) SetReadOnly(readOnly bool) { d.readOnly = readOnly }

// IsReadOnly is isReadOnly.
func (d *Definition) IsReadOnly() bool { return d.readOnly }

// SetName is setName.
func (d *Definition) SetName(name string) { d.name = name }

// GetName is getName; java.NullString when the transaction has no name.
func (d *Definition) GetName() string { return d.name }

var propagationNames = map[int32]string{
	PropagationRequired: "PROPAGATION_REQUIRED", PropagationSupports: "PROPAGATION_SUPPORTS",
	PropagationMandatory: "PROPAGATION_MANDATORY", PropagationRequiresNew: "PROPAGATION_REQUIRES_NEW",
	PropagationNotSupported: "PROPAGATION_NOT_SUPPORTED", PropagationNever: "PROPAGATION_NEVER",
	PropagationNested: "PROPAGATION_NESTED",
}

var isolationNames = map[int32]string{
	IsolationDefault: "ISOLATION_DEFAULT", IsolationReadUncommitted: "ISOLATION_READ_UNCOMMITTED",
	IsolationReadCommitted: "ISOLATION_READ_COMMITTED", IsolationRepeatableRead: "ISOLATION_REPEATABLE_READ",
	IsolationSerializable: "ISOLATION_SERIALIZABLE",
}

// ToString is DefaultTransactionDefinition.toString:
// "PROPAGATION_REQUIRED,ISOLATION_DEFAULT,timeout_5,readOnly".
func (d *Definition) ToString() string {
	s := propagationNames[d.propagation] + "," + isolationNames[d.isolation]
	if d.timeout != TimeoutDefault {
		s += ",timeout_" + java.IntToString(d.timeout)
	}
	if d.readOnly {
		s += ",readOnly"
	}
	return s
}
