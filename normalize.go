// Copyright 2020 PingCAP, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// See the License for the specific language governing permissions and
// limitations under the License.

package errors

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"

	"go.uber.org/atomic"
)

var _ fmt.Formatter = (*redactFormatter)(nil)
var _ fmt.Formatter = redactedArg{}

// RedactLogEnabled defines whether the arguments of Error need to be redacted.
var RedactLogEnabled atomic.String

const (
	RedactLogEnable  string = "ON"
	RedactLogDisable        = "OFF"
	RedactLogMarker         = "MARKER"
)

// ErrCode represents a specific error type in a error class.
// Same error code can be used in different error classes.
type ErrCode int

// ErrCodeText is a textual error code that represents a specific error type in a error class.
type ErrCodeText string

type ErrorID string
type RFCErrorCode string

// HackedStr can provide a stable string snapshot for unsafe/ephemeral string sources.
// The method name intentionally uses FreezeStr instead of Clone so normal clone-style
// types are not accidentally treated as error-format arguments.
// During error construction, arguments implementing this interface are replaced
// with FreezeStr() so deferred error formatting does not observe later mutations.
type HackedStr interface {
	FreezeStr() string
}

// Error is the 'prototype' of a type of errors.
//
// The Gen* and FastGen* methods copy the argument slice, but do not deep-copy its
// values. Argument values and any data they reference must remain immutable for
// the lifetime of the generated error, since message formatting is deferred.
// This includes byte buffers, strings created with unsafe conversions, and the
// state used by error, fmt.Stringer, and fmt.Formatter implementations. Callers
// must copy mutable data before passing it as an argument, or use HackedStr for
// ephemeral string sources.
//
// Use DefineError to make a *Error:
// var ErrUnavailable = errors.Normalize("Region %d is unavailable", errors.RFCCodeText("Unavailable"))
//
// "throw" it at runtime:
//
//	func Somewhat() error {
//	    ...
//	    if err != nil {
//	        // generate a stackful error use the message template at defining,
//	        // also see FastGen(it's stackless), GenWithStack(it uses custom message template).
//	        return ErrUnavailable.GenWithStackByArgs(region.ID)
//	    }
//	}
//
// testing whether an error belongs to a prototype:
//
//	if ErrUnavailable.Equal(err) {
//	    // handle this error.
//	}
type Error struct {
	code ErrCode
	// codeText is the textual describe of the error code
	codeText ErrCodeText
	// message is a template of the description of this error.
	// printf-style formatting is enabled.
	message string
	// redactArgsPos defines the positions of arguments in message that need to be redacted.
	// And it is controlled by the global var RedactLogEnabled.
	// For example, an original error is `Duplicate entry 'PRIMARY' for key 'key'`,
	// when RedactLogEnabled is ON and redactArgsPos is [0, 1], the error is `Duplicate entry '?' for key '?'`.
	// when RedactLogEnabled is MARKER and redactArgsPos is [0, 1], the error is `Duplicate entry '‹..›' for key '‹..›'`.
	redactArgsPos []int
	// Cause is used to warp some third party error.
	cause error
	args  []any
	file  string
	line  int
}

var _ messenger = (*Error)(nil)
var _ fmt.Formatter = (*Error)(nil)

// Code returns the numeric code of this error.
// ID() will return textual error if there it is,
// when you just want to get the purely numeric error
// (e.g., for mysql protocol transmission.), this would be useful.
func (e *Error) Code() ErrCode {
	return e.code
}

// Code returns ErrorCode, by the RFC:
//
// The error code is a 3-tuple of abbreviated component name, error class and error code,
// joined by a colon like {Component}:{ErrorClass}:{InnerErrorCode}.
func (e *Error) RFCCode() RFCErrorCode {
	return RFCErrorCode(e.ID())
}

// ID returns the ID of this error.
func (e *Error) ID() ErrorID {
	if e.codeText != "" {
		return ErrorID(e.codeText)
	}
	return ErrorID(strconv.Itoa(int(e.code)))
}

// Location returns the location where the error is created,
// implements juju/errors locationer interface.
func (e *Error) Location() (file string, line int) {
	return e.file, e.line
}

// MessageTemplate returns the error message template of this error.
func (e *Error) MessageTemplate() string {
	return e.message
}

// Args returns the message arguments of this error.
func (e *Error) Args() []any {
	return e.args
}

// Error implements error interface.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.cause != nil {
		return fmt.Sprintf("[%s]%s: %s", e.RFCCode(), e.GetMsg(), e.cause.Error())
	}
	return fmt.Sprintf("[%s]%s", e.RFCCode(), e.GetMsg())
}

func (e *Error) Format(s fmt.State, verb rune) {
	switch verb {
	case 'v':
		if s.Flag('+') {
			if e != nil && e.cause != nil {
				fmt.Fprintf(s, "%+v\n", e.cause)
				fmt.Fprintf(s, "[%s]%s", e.RFCCode(), e.GetMsg())
				return
			}
			fmt.Fprint(s, e.Error())
			return
		}
		fallthrough
	case 's':
		fmt.Fprint(s, e.Error())
	case 'q':
		fmt.Fprintf(s, "%q", e.Error())
	}
}

func (e *Error) GetMsg() string {
	if len(e.args) > 0 {
		return fmt.Sprintf(e.message, e.args...)
	}
	return e.message
}

func freezeHackedStringArgs(args []any) []any {
	// Redaction and freezing must not modify the caller's backing array.
	args = slices.Clone(args)
	for i := range args {
		if arg, ok := args[i].(HackedStr); ok {
			args[i] = arg.FreezeStr()
		}
	}
	return args
}

func (e *Error) GetSelfMsg() string {
	return e.GetMsg()
}

func (e *Error) fillLineAndFile(skip int) {
	// skip this
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		e.file = "<unknown>"
		e.line = -1
		return
	}
	e.file = file
	e.line = line
}

// GenWithStack generates a new *Error with the same class and code, and a new formatted message.
func (e *Error) GenWithStack(format string, args ...any) error {
	err := *e
	err.message = format
	err.args = freezeHackedStringArgs(args)
	RedactErrorArg(err.args, e.redactArgsPos)
	err.fillLineAndFile(1)
	return AddStack(&err)
}

// GenWithStackByArgs generates a new *Error with the same class and code, and new arguments.
func (e *Error) GenWithStackByArgs(args ...any) error {
	err := *e
	err.setArgs(args)
	err.fillLineAndFile(1)
	return AddStack(&err)
}

func (e *Error) setArgs(args []any) {
	e.args = freezeHackedStringArgs(args)
	RedactErrorArg(e.args, e.redactArgsPos)
}

// FastGen generates a new *Error with the same class and code, and a new formatted message.
// This will not call runtime.Caller to get file and line.
func (e *Error) FastGen(format string, args ...any) error {
	err := *e
	err.message = format
	err.args = freezeHackedStringArgs(args)
	RedactErrorArg(err.args, e.redactArgsPos)
	return SuspendStack(&err)
}

// FastGen generates a new *Error with the same class and code, and a new arguments.
// This will not call runtime.Caller to get file and line.
func (e *Error) FastGenByArgs(args ...any) error {
	err := *e
	err.args = freezeHackedStringArgs(args)
	RedactErrorArg(err.args, e.redactArgsPos)
	return SuspendStack(&err)
}

// Equal checks if err is equal to e.
func (e *Error) Equal(err error) bool {
	originErr := Cause(err)
	if originErr == nil {
		return false
	}
	if error(e) == originErr {
		return true
	}
	inErr, ok := originErr.(*Error)
	if !ok {
		return false
	}
	idEquals := e.ID() == inErr.ID()
	return idEquals
}

// NotEqual checks if err is not equal to e.
func (e *Error) NotEqual(err error) bool {
	return !e.Equal(err)
}

// RedactErrorArg redacts the args by position if RedactLogEnabled is enabled.
func RedactErrorArg(args []any, position []int) {
	switch RedactLogEnabled.Load() {
	case RedactLogEnable:
		for _, pos := range position {
			if len(args) > pos {
				args[pos] = redactedArg{}
			}
		}
	case RedactLogMarker:
		for _, pos := range position {
			if len(args) > pos {
				args[pos] = &redactFormatter{args[pos]}
			}
		}
	}
}

// ErrorEqual returns a boolean indicating whether err1 is equal to err2.
func ErrorEqual(err1, err2 error) bool {
	e1 := Cause(err1)
	e2 := Cause(err2)

	if e1 == e2 {
		return true
	}

	if e1 == nil || e2 == nil {
		return e1 == e2
	}

	te1, ok1 := e1.(*Error)
	te2, ok2 := e2.(*Error)
	if ok1 && ok2 {
		return te1.Equal(te2)
	}

	return e1.Error() == e2.Error()
}

// ErrorNotEqual returns a boolean indicating whether err1 isn't equal to err2.
func ErrorNotEqual(err1, err2 error) bool {
	return !ErrorEqual(err1, err2)
}

type jsonError struct {
	// Deprecated field, please use `RFCCode` instead.
	Class   int    `json:"class"`
	Code    int    `json:"code"`
	Msg     string `json:"message"`
	RFCCode string `json:"rfccode"`
}

func (e *Error) Wrap(err error) *Error {
	if err != nil {
		newErr := *e
		newErr.cause = err
		return &newErr
	}
	return nil
}

// Unwrap returns cause of the error.
// It allows Error to work with errors.Is() and errors.As() from the Go
// standard package.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// Is checks if e has the same error ID with other.
// It allows Error to work with errors.Is() from the Go standard package.
func (e *Error) Is(other error) bool {
	err, ok := other.(*Error)
	if !ok {
		return false
	}
	return (e == nil && err == nil) || (e != nil && err != nil && e.ID() == err.ID())
}

func (e *Error) Cause() error {
	root := Unwrap(e.cause)
	if root == nil {
		return e.cause
	}
	return root
}

// FastGenWithCause generates a stackless error with the same class and code,
// using the cause's error text as a literal message without formatting arguments.
// Only use it as errorTemplate.Wrap(err).FastGenWithCause(),
// and errorTemplate should not expect any arguments.
// To format the template with arguments, use FastGenByArgs instead.
func (e *Error) FastGenWithCause(args ...any) error {
	// Handle deprecated usage.
	if len(args) > 0 {
		return e.FastGenByArgs(args...)
	}
	err := *e
	if e.cause != nil {
		err.message = e.cause.Error()
	}
	err.args = nil
	return SuspendStack(&err)
}

// GenWithStackByCause generates an error with a stack trace and the same class
// and code, using the cause's error text as a literal message without formatting arguments.
// Only use it as errorTemplate.Wrap(err).GenWithStackByCause(),
// and errorTemplate should not expect any arguments.
// To format the template with arguments, use GenWithStackByArgs instead.
func (e *Error) GenWithStackByCause(args ...any) error {
	err := *e
	// Handle deprecated usage.
	// FIXME: should forward to GenWithStackByArgs directly, but that messes up stack trace, so here we are.
	if len(args) > 0 {
		err.setArgs(args)
	} else {
		if err.cause != nil {
			err.message = err.cause.Error()
		}
		err.args = nil
	}
	err.fillLineAndFile(1)
	return AddStack(&err)
}

type NormalizeOption func(*Error)

func RedactArgs(pos []int) NormalizeOption {
	return func(e *Error) {
		e.redactArgsPos = pos
	}
}

// RFCCodeText returns a NormalizeOption to set RFC error code.
func RFCCodeText(codeText string) NormalizeOption {
	return func(e *Error) {
		e.codeText = ErrCodeText(codeText)
	}
}

// MySQLErrorCode returns a NormalizeOption to set error code.
func MySQLErrorCode(code int) NormalizeOption {
	return func(e *Error) {
		e.code = ErrCode(code)
	}
}

// Normalize creates a new Error object.
func Normalize(message string, opts ...NormalizeOption) *Error {
	e := &Error{
		message: message,
	}
	for _, opt := range opts {
		opt(e)
	}
	return e
}

type redactedArg struct{}

func (redactedArg) Format(f fmt.State, _ rune) {
	fmt.Fprint(f, "?")
}

type redactFormatter struct {
	arg any
}

func (e *redactFormatter) Format(f fmt.State, verb rune) {
	origin := fmt.Sprintf(fmt.FormatString(f, verb), e.arg)
	fmt.Fprintf(f, "‹")
	for _, c := range origin {
		if c == '‹' || c == '›' {
			fmt.Fprintf(f, "%c", c)
			fmt.Fprintf(f, "%c", c)
		} else {
			fmt.Fprintf(f, "%c", c)
		}
	}
	fmt.Fprintf(f, "›")
}
