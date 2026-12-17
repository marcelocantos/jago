// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import "strings"

// ServletContextPath is ServletContext.getContextPath() for the value
// of server.servlet.context-path. Tomcat 11.0.27, asked for the path
// "/petclinic/", stores "/petclinic" (recorded in
// rt/jdbc/testdata/t29record/recorded.json: the context path, and the
// Location of sendRedirect of that path plus "/swagger-ui/index.html").
// The root context is the empty string.
func ServletContextPath(configured string) string {
	return strings.TrimRight(configured, "/")
}
