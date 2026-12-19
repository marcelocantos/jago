// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/child"
)

// TestFdlibmHasNoFusedMultiplyAdd fails if the compiler fused a
// multiplication and an addition in the fdlibm port, which would change
// the last bit of a result from the JDK's (strict) one. Only
// architectures with a fused instruction can fail it.
func TestFdlibmHasNoFusedMultiplyAdd(t *testing.T) {
	switch runtime.GOARCH {
	case "arm64", "ppc64", "ppc64le", "s390x", "riscv64":
	default:
		t.Skip("the compiler does not fuse on " + runtime.GOARCH)
	}
	cmd := child.Command("go", "build", "-a", "-gcflags=-S", ".")
	out, _ := cmd.CombinedOutput()
	re := regexp.MustCompile(`fdlibm\.go:(\d+)\)\s+(FMADD|FMSUB|FNMADD|FNMSUB|FMADDD|FMSUBD|FNMADDD|FNMSUBD|FMADDS|FMA\w*)\b`)
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if m := re.FindStringSubmatch(line); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			t.Errorf("fdlibm.go:%s: fused %s; write the product with mul", m[1], m[2])
		}
	}
}
