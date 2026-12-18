// Package errors supplies the small error API used by the OCR adapter.
// This independent implementation uses the Go standard library directly.
package errors

import (
	"errors"
	"fmt"
)

func Wrap(err error) error { return err }

var New = errors.New
var Join = errors.Join
var Errorf = fmt.Errorf
