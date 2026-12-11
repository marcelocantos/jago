// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

// TestingNotValid returns a MethodArgumentNotValidException of the
// Spring class. The class field is not settable from another package,
// and the advice test lives there so it can import webjava.
func TestingNotValid() *MethodArgumentNotValidException {
	e := &MethodArgumentNotValidException{}
	e.class = springWeb + "bind.MethodArgumentNotValidException"
	return e
}

// TestingNotReadable returns an HttpMessageNotReadableException of the
// Spring class.
func TestingNotReadable() *HttpMessageNotReadableException {
	e := &HttpMessageNotReadableException{}
	e.class = "org.springframework.http.converter.HttpMessageNotReadableException"
	return e
}
