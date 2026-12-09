// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
)

// parseApplicationJSON flattens the value of SPRING_APPLICATION_JSON
// as Boot's SpringApplicationJsonEnvironmentPostProcessor does.
func parseApplicationJSON(text string) (*document, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: trailing text")
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("config: Cannot parse JSON of spring.application.json: not an object")
	}
	d := newDocument()
	for k, val := range m {
		jsonExtract(d, k, val)
	}
	return d, nil
}

func jsonExtract(d *document, name string, v any) {
	switch v := v.(type) {
	case map[string]any:
		if len(v) == 0 {
			d.put(name, "")
			return
		}
		for k, val := range v {
			jsonExtract(d, name+"."+k, val)
		}
	case []any:
		if len(v) == 0 {
			d.put(name, "")
			return
		}
		for i, val := range v {
			jsonExtract(d, name+"["+strconv.Itoa(i)+"]", val)
		}
	case nil:
		d.put(name, "")
	case bool:
		d.put(name, strconv.FormatBool(v))
	case json.Number:
		d.put(name, jsonNumber(v))
	case string:
		d.put(name, v)
	}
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
	if err != nil {
		return s
	}
	return javaDouble(f)
}
