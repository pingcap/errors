package main

import (
	"github.com/pingcap/errors"
)

var ErrSample = errors.Normalize("sample error", errors.RFCCodeText("SAMPLE:ErrSample"))

func main() {
	eOk1 := ErrSample.FastGenByArgs()
	eOk2 := ErrSample.Wrap(eOk1).FastGenWithCause()
	eOk3 := ErrSample.Wrap(eOk2).GenWithStackByCause()
	eInvalid1 := ErrSample.FastGenWithCause(eOk1) // should lint this line
	eInvalid2 := ErrSample.GenWithStackByCause(eOk1) // should lint this line

	_ = eOk1
	_ = eOk2
	_ = eOk3
	_ = eInvalid1
	_ = eInvalid2
}
