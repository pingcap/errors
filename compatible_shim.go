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
	"encoding/json"
	"strconv"
	"strings"
)

// class2RFCCode is used for compatible with old version of TiDB. When
// marshal Error to json, old version of TiDB contain a 'class' field
// which is represented for error class. In order to parse and convert
// json to errors.Error, using this map to convert error class to RFC
// error code text. here is reference:
// https://github.com/pingcap/parser/blob/release-3.0/terror/terror.go#L58
var class2RFCCode = []string{
	"",           // 0 (reserved)
	"autoid",     // 1
	"ddl",        // 2
	"domain",     // 3
	"evaluator",  // 4
	"executor",   // 5
	"expression", // 6
	"admin",      // 7
	"kv",         // 8
	"meta",       // 9
	"planner",    // 10
	"parser",     // 11
	"perfschema", // 12
	"privilege",  // 13
	"schema",     // 14
	"server",     // 15
	"struct",     // 16
	"variable",   // 17
	"xeval",      // 18
	"table",      // 19
	"types",      // 20
	"global",     // 21
	"mocktikv",   // 22
	"json",       // 23
	"tikv",       // 24
	"session",    // 25
	"plugin",     // 26
	"util",       // 27
}
var rfcCode2class map[string]int

func init() {
	rfcCode2class = make(map[string]int)
	for k, v := range class2RFCCode {
		if k > 0 {
			rfcCode2class[v] = k
		}
	}
}

// MarshalJSON implements the json.Marshaler interface.
//
// Note that this method cannot preserve a "registered" status, because the
// registry is inaccessible when unmarshaling and the original global registry
// has been removed. This method is kept for compatibility.
func (e *Error) MarshalJSON() ([]byte, error) {
	ec, _, _ := strings.Cut(string(e.codeText), ":")
	class, _ := rfcCode2class[ec]
	return json.Marshal(&jsonError{
		Class:   class,
		Code:    int(e.code),
		Msg:     e.GetMsg(),
		RFCCode: string(e.codeText),
	})
}

// UnmarshalJSON implements the json.Unmarshaler interface.
//
// It decodes into a fresh Error, all pre-existing fields will be reset.
// Use a locally defined prototype when generating an error with new arguments.
//
// Note that this method cannot create a "registered" error, because the
// registry is inaccessible in this context and the original global registry
// has been removed. This method is kept for compatibility.
func (e *Error) UnmarshalJSON(data []byte) error {
	var tErr jsonError
	if err := json.Unmarshal(data, &tErr); err != nil {
		return Trace(err)
	}
	e.codeText = ErrCodeText(tErr.RFCCode)
	if tErr.RFCCode == "" {
		if tErr.Class > 0 && tErr.Class < len(class2RFCCode) {
			e.codeText = ErrCodeText(class2RFCCode[tErr.Class] + ":" + strconv.Itoa(tErr.Code))
		}
	}
	e.code = ErrCode(tErr.Code)
	e.message = tErr.Msg
	e.args = nil
	e.cause = nil
	e.redactArgsPos = nil
	e.file = ""
	e.line = 0
	return nil
}
