package macos

// The Settings dialog's HTTPS section (TODO item 35) asks the app's Go code
// what its files and address make, as they change: the dialog calls
// lsl_describe_https, exported below, which runs the function the app set
// with SetHTTPSDescriber. All checking stays in Go. A file with an //export
// may only declare things in its C preamble.

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"sync"
)

// HTTPSQuery is the HTTPS section's fields as they stand, with the General
// tab's address and port.
type HTTPSQuery struct {
	On bool `json:"on"`
	// MadeByApp is the certificate the app makes (TODO item 95), in place
	// of the files.
	MadeByApp   bool   `json:"madeByApp"`
	Certificate string `json:"certificate"`
	Key         string `json:"key"`
	LinkHost    string `json:"linkHost"`
	ListenHost  string `json:"listenHost"`
	ListenPort  string `json:"listenPort"`
}

// HTTPSReport is what the section shows: whether HTTPS can be turned on at
// that address, and why not; the automatic address for links, as the
// field's placeholder; and the status line, with whether it's a problem.
type HTTPSReport struct {
	Usable      bool   `json:"usable"`
	Placeholder string `json:"placeholder"`
	Status      string `json:"status"`
	Problem     bool   `json:"problem"`
	// For the certificate the app makes: its authority's certificate file,
	// once there is one, for Export and Trust on This Mac, and whether this
	// Mac trusts it.
	Authority string `json:"authority"`
	Trusted   bool   `json:"trusted"`
}

var (
	describerMu sync.Mutex
	describer   func(HTTPSQuery) HTTPSReport
)

// SetHTTPSDescriber sets what the HTTPS section asks as its fields change.
func SetHTTPSDescriber(f func(HTTPSQuery) HTTPSReport) {
	describerMu.Lock()
	defer describerMu.Unlock()
	describer = f
}

//export lsl_describe_https
func lsl_describe_https(query *C.char) *C.char {
	describerMu.Lock()
	f := describer
	describerMu.Unlock()
	report := HTTPSReport{Usable: true}
	var q HTTPSQuery
	if f != nil && json.Unmarshal([]byte(C.GoString(query)), &q) == nil {
		report = f(q)
	}
	b, _ := json.Marshal(report) // strings and booleans always marshal
	return C.CString(string(b))
}
