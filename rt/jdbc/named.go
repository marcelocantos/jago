// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import "github.com/marcelocantos/jago/rt/java"

// NamedTemplate is Spring's NamedParameterJdbcTemplate.
type NamedTemplate struct {
	java.Object
	jdbc *Template
}

// NewNamedTemplate is new NamedParameterJdbcTemplate(jdbcTemplate).
func NewNamedTemplate(t *Template) *NamedTemplate {
	n := &NamedTemplate{jdbc: t}
	n.SetSelf(n)
	return n
}

// Client is Spring's JdbcClient.
type Client struct {
	java.Object
	named *NamedTemplate
}

// NewClient is JdbcClient.create(jdbcTemplate).
func NewClient(t *Template) *Client {
	c := &Client{named: NewNamedTemplate(t)}
	c.SetSelf(c)
	return c
}
