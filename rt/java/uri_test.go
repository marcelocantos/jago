// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"strings"
	"testing"
)

// D81: toASCIIString normalizes to NFC before encoding; the runtime has
// no normaliser, so text NFC could change is refused, and text it cannot
// change is encoded (the generator gen/uri compares that with the JVM).
func TestURIToASCIIStringRefusesWhatNFCWouldChange(t *testing.T) {
	refused := func(s string) (msg string) {
		defer func() {
			if r := recover(); r != nil {
				if e, ok := r.(*UnsupportedOperationException); ok {
					msg = e.GetMessage()
					return
				}
				panic(r)
			}
		}()
		URICreate(s).ToASCIIString()
		return ""
	}
	for _, s := range []string{"http://x/é", "http://x/Å", "http://x/가", "http://x/ạ́"} {
		if msg := refused(s); !strings.Contains(msg, "NFC") {
			t.Errorf("%q: not refused (%q)", s, msg)
		}
	}
	if got := URICreate("http://x/é?q=å").ToASCIIString(); got != "http://x/%C3%A9?q=%C3%A5" {
		t.Errorf("precomposed text: %q", got)
	}
}
