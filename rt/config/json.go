// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
)

// parseApplicationJSON flattens the value of SPRING_APPLICATION_JSON
// as Boot's SpringApplicationJsonEnvironmentPostProcessor does: object
// members in document order, a later member replacing an earlier one
// of the same flattened name.
func parseApplicationJSON(text string) (*document, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	d := newDocument()
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: %w", err)
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: not an object")
	}
	if err := jsonMembers(dec, d, ""); err != nil {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: trailing text")
	}
	return d, nil
}

// jsonMembers reads the members of an object whose "{" has been consumed.
func jsonMembers(dec *json.Decoder, d *document, prefix string) error {
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		if err := jsonValue(dec, d, prefix+kt.(string)); err != nil {
			return err
		}
	}
	_, err := dec.Token() // "}"
	return err
}

// jsonValue reads one value and stores it under name.
func jsonValue(dec *json.Decoder, d *document, name string) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch v := tok.(type) {
	case json.Delim:
		if v == '{' {

			// An empty object is the property itself, with an empty value.
			if !dec.More() {
				_, err := dec.Token()
				d.put(name, "")
				return err
			}

			return jsonMembers(dec, d, name+".")
		}
		// An array.
		if !dec.More() {
			_, err := dec.Token()
			d.put(name, "")
			return err
		}
		for i := 0; dec.More(); i++ {
			if err := jsonValue(dec, d, name+"["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	case nil:
		d.put(name, "")
	case bool:
		d.put(name, strconv.FormatBool(v))
	case json.Number:
		d.put(name, jsonNumber(v))
	case string:
		d.put(name, v)
	}
	return nil
}

// jsonNumber renders a JSON number as Jackson's value prints in Java:
// integers in full, other numbers as a double.
func jsonNumber(n json.Number) string {
	s := string(n)
	if !strings.ContainsAny(s, ".eE") {
		if i, ok := new(big.Int).SetString(s, 10); ok {
			return i.String()
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return s
	}
	return javaDouble(f)
}
