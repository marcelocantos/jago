// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// URL is a parsed jdbc:postgresql URL.
type URL struct {
	Host     string
	Port     int
	Database string
	// Props are the URL's query parameters, by pgjdbc's property name.
	Props map[string]string
}

// ParseURL parses "jdbc:postgresql://host[:port]/database?key=value&...".
// A URL with several hosts (failover) is refused.
func ParseURL(raw string) (*URL, error) {
	const scheme = "jdbc:postgresql:"
	if !strings.HasPrefix(raw, scheme) {
		return nil, fmt.Errorf("data source URL %q: only jdbc:postgresql: URLs are supported", raw)
	}
	rest := raw[len(scheme):]
	u := &URL{Host: "localhost", Port: 5432, Props: map[string]string{}}
	query := ""
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		rest, query = rest[:i], rest[i+1:]
	}
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		hostport := rest
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			hostport, u.Database = rest[:i], rest[i+1:]
		}
		if strings.Contains(hostport, ",") {
			return nil, fmt.Errorf("data source URL %q: several hosts (failover) are not supported", raw)
		}
		if hostport != "" {
			host, port := hostport, ""
			if strings.HasPrefix(hostport, "[") {
				end := strings.IndexByte(hostport, ']')
				if end < 0 {
					return nil, fmt.Errorf("data source URL %q: unterminated IPv6 address", raw)
				}
				host = hostport[1:end]
				port = strings.TrimPrefix(hostport[end+1:], ":")
			} else if i := strings.LastIndexByte(hostport, ':'); i >= 0 {
				host, port = hostport[:i], hostport[i+1:]
			}
			u.Host = host
			if port != "" {
				n, err := strconv.Atoi(port)
				if err != nil || n < 1 || n > 65535 {
					return nil, fmt.Errorf("data source URL %q: invalid port %q", raw, port)
				}
				u.Port = n
			}
		}
	} else {
		u.Database = rest
	}
	var err error
	if u.Database, err = url.PathUnescape(u.Database); err != nil {
		return nil, fmt.Errorf("data source URL %q: %w", raw, err)
	}
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		if k, err = url.QueryUnescape(k); err != nil {
			return nil, fmt.Errorf("data source URL %q: %w", raw, err)
		}
		if v, err = url.QueryUnescape(v); err != nil {
			return nil, fmt.Errorf("data source URL %q: %w", raw, err)
		}
		u.Props[k] = v
	}
	return u, nil
}

// Driver properties that change nothing the application or the server
// can observe at the level this pack works at (how the driver logs
// and buffers), accepted and ignored. The properties about preparing
// statements and binary transfer are not among them: they decide how
// ResultSet getters read a statement that has been executed often
// (warm.go), and are read below.
// serverVersion is the form of a version pgjdbc's ServerVersion.from
// reads.
var serverVersion = regexp.MustCompile(`^\d+(\.\d+){0,2}$`)

var ignoredProps = map[string]bool{
	"loggerLevel": true, "loggerFile": true, "logUnclosedConnections": true, "logServerErrorDetail": false,
	"tcpKeepAlive": true, "tcpNoDelay": true, "databaseMetadataCacheFields": true,
	"databaseMetadataCacheFieldsMiB": true, "sendBufferSize": true, "receiveBufferSize": true,
}

// Driver properties accepted only with the value that is this pack's
// (and pgjdbc's default) behaviour.
var fixedProps = map[string][]string{
	"reWriteBatchedInserts":     {"false"},
	"preferQueryMode":           {"extended"},
	"autosave":                  {"never"},
	"readOnlyMode":              {"transaction"},
	"defaultRowFetchSize":       {"0"},
	"targetServerType":          {"any"},
	"readOnly":                  {"false"},
	"escapeSyntaxCallMode":      {"select"},
	"quoteReturningIdentifiers": {"true"},
	"socketTimeout":             {"0"},
	// Which column types are transferred in binary form after a
	// statement is server-prepared: only pgjdbc's default set is
	// implemented.
	"binaryTransferEnable":  {""},
	"binaryTransferDisable": {""},
	// The statement cache is bounded by entries here, not by size.
	"preparedStatementCacheSizeMiB": {"5"},
	"cancelSignalTimeout":           {"10"},
	"logServerErrorDetail":          {"true"},
	// allow (the default) and disable start in plain text, as the pack
	// does; prefer and require send a GSSENCRequest first, which a
	// server built with GSSAPI answers by starting GSS authentication.
	"gssEncMode": {"allow", "disable"},
	"stringtype": {"varchar", "unspecified"},
	// true would make ResultSet.findColumn match labels exactly.
	"disableColumnSanitiser": {"false"},
}

// Options is what the URL's properties ask of the driver.
type Options struct {
	User            string
	Password        string
	ApplicationName string
	CurrentSchema   string
	SSLMode         string
	SSLRootCert     string
	SSLCert         string
	SSLKey          string
	ServerOptions   string
	ConnectTimeout  time.Duration
	// LoginTimeout bounds the whole of establishing a connection
	// (loginTimeout); zero leaves it to the pool.
	LoginTimeout time.Duration
	// StringTypeUnspecified is stringtype=unspecified: strings are
	// sent without a parameter type.
	StringTypeUnspecified bool
	// PrepareThreshold is prepareThreshold: how many executions of a
	// PreparedStatement's text on a connection before pgjdbc prepares
	// it on the server (0: never). CacheQueries is
	// preparedStatementCacheQueries: how many statement texts a
	// connection remembers. BinaryTransfer is binaryTransfer.
	PrepareThreshold int
	CacheQueries     int
	BinaryTransfer   bool
}

// DriverOptions reads the URL's properties. A property this pack does
// not implement is an error naming it.
func (u *URL) DriverOptions() (*Options, error) {
	o := &Options{SSLMode: "prefer", ApplicationName: "PostgreSQL JDBC Driver", ConnectTimeout: 10 * time.Second,
		PrepareThreshold: DefaultPrepareThreshold, CacheQueries: DefaultCacheQueries, BinaryTransfer: true}
	keys := make([]string, 0, len(u.Props))
	for k := range u.Props {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := u.Props[k]
		switch k {
		case "user":
			o.User = v
		case "password":
			o.Password = v
		case "ApplicationName":
			o.ApplicationName = v
		case "currentSchema":
			o.CurrentSchema = v
		case "options":
			o.ServerOptions = v
		case "ssl":
			// ssl=true without sslmode is verify-full, which needs the
			// server's certificate chain (sslrootcert): not measured
			// against a TLS server, so refused like verify-full.
			switch v {
			case "false":
				if _, set := u.Props["sslmode"]; !set {
					o.SSLMode = "disable"
				}
			default:
				return nil, fmt.Errorf("data source URL property ssl=%s is not supported (only false; use sslmode)", v)
			}
		case "sslmode":
			// The modes the fixtures show against a server without TLS
			// (jdbc/r3-config-keys); the verifying modes and the
			// certificate files are not measured.
			switch v {
			case "disable", "allow", "prefer", "require":
				o.SSLMode = v
			default:
				return nil, fmt.Errorf("data source URL property sslmode=%s is not supported (disable, allow, prefer, require)", v)
			}
		case "connectTimeout":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("data source URL property %s=%s is not a number of seconds", k, v)
			}
			o.ConnectTimeout = time.Duration(n) * time.Second
		case "prepareThreshold":
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("data source URL property %s=%s is not a number", k, v)
			}
			if n < 0 {
				// A negative threshold forces binary transfer from the
				// first execution, with an extra round trip to describe
				// each statement.
				return nil, fmt.Errorf("data source URL property %s=%s is not supported (a negative threshold forces binary transfer)", k, v)
			}
			o.PrepareThreshold = n
		case "preparedStatementCacheQueries":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("data source URL property %s=%s is not a number of statements", k, v)
			}
			o.CacheQueries = n
		case "binaryTransfer":
			switch v {
			case "true":
			case "false":
				o.BinaryTransfer = false
			default:
				return nil, fmt.Errorf("data source URL property %s=%s is not true or false", k, v)
			}
		case "loginTimeout":
			// Seconds, with a fraction allowed (Driver.timeout).
			f, err := strconv.ParseFloat(v, 32)
			if err != nil || f < 0 {
				return nil, fmt.Errorf("data source URL property %s=%s is not a number of seconds", k, v)
			}
			o.LoginTimeout = time.Duration(f * float64(time.Second))
		default:
			if allowed, ok := fixedProps[k]; ok {
				found := false
				for _, a := range allowed {
					found = found || a == v
				}
				if !found {
					return nil, fmt.Errorf("data source URL property %s=%s is not supported (supported: %s)", k, v, strings.Join(allowed, ", "))
				}
				if k == "stringtype" {
					o.StringTypeUnspecified = v == "unspecified"
				}
				continue
			}
			if ignoredProps[k] {
				continue
			}
			if k == "assumeMinServerVersion" {
				// It decides whether application_name and
				// extra_float_digits go in the startup packet or are
				// set by statements after it (D13), which leaves the
				// session the same; a value pgjdbc cannot read as a
				// version is refused.
				if !serverVersion.MatchString(v) {
					return nil, fmt.Errorf("data source URL property assumeMinServerVersion=%s is not supported (a version such as 9.4 or 16)", v)
				}
				continue
			}
			return nil, fmt.Errorf("data source URL property %q is not supported", k)
		}
	}
	return o, nil
}
