// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestFdlibmAgainstJDK compares each ported function with the bits
// StrictMath returned on the JDK for the recorded inputs (written by
// gen/fdlibm/Gen.java).
func TestFdlibmAgainstJDK(t *testing.T) {
	unary := map[string]func(float64) float64{
		"exp": FdExp, "expwide": FdExp, "log": FdLog, "log10": FdLog10, "expm1": FdExpm1, "log1p": FdLog1p,
		"sin": FdSin, "sinbig": FdSin, "cos": FdCos, "tan": FdTan, "asin": FdAsin, "acos": FdAcos, "atan": FdAtan,
		"cbrt": FdCbrt, "sinh": FdSinh, "cosh": FdCosh, "tanh": FdTanh,
	}
	binary := map[string]func(float64, float64) float64{"pow": FdPow, "powwide": FdPow, "atan2": FdAtan2, "hypot": FdHypot}
	parse := func(s string) float64 {
		v, err := strconv.ParseUint(s, 16, 64)
		if err != nil {
			t.Fatal(err)
		}
		return math.Float64frombits(v)
	}
	run := func(name string, check func(f []string) (got, want float64, in string)) {
		file, err := os.Open("testdata/fdlibm/" + name + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		sc := bufio.NewScanner(file)
		n, bad := 0, 0
		for sc.Scan() {
			f := strings.Fields(sc.Text())
			got, want, in := check(f)
			n++
			if math.Float64bits(got) != math.Float64bits(want) && !(got != got && want != want) {
				if bad++; bad <= 5 {
					t.Errorf("%s(%s) = %v (%x), StrictMath's %v (%x)", name, in, got, math.Float64bits(got), want, math.Float64bits(want))
				}
			}
		}
		if bad > 5 {
			t.Errorf("%s: %d of %d differ", name, bad, n)
		}
	}
	for name, fn := range unary {
		fn := fn
		t.Run(name, func(t *testing.T) {
			run(name, func(f []string) (float64, float64, string) {
				x := parse(f[0])
				return fn(x), parse(f[1]), strconv.FormatFloat(x, 'g', -1, 64)
			})
		})
	}
	for name, fn := range binary {
		fn := fn
		t.Run(name, func(t *testing.T) {
			run(name, func(f []string) (float64, float64, string) {
				x, y := parse(f[0]), parse(f[1])
				return fn(x, y), parse(f[2]), strconv.FormatFloat(x, 'g', -1, 64) + ", " + strconv.FormatFloat(y, 'g', -1, 64)
			})
		})
	}
}
