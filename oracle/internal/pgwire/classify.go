// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/marcelocantos/jago/oracle/internal/pgval"
)

// Kind classifies a statement for comparison.
type Kind string

const (
	// KindWrite changes data: INSERT, UPDATE, DELETE, MERGE, COPY,
	// TRUNCATE, CALL, DO, or a WITH that contains one of these.
	KindWrite Kind = "write"
	// KindLock reads with a row lock (SELECT … FOR UPDATE/SHARE). Locks
	// decide behaviour under concurrency, so they compare like writes.
	KindLock Kind = "lock"
	// KindRead reads without locking.
	KindRead Kind = "read"
	// KindDDL changes the schema.
	KindDDL Kind = "ddl"
	// KindTx is a transaction boundary or savepoint.
	KindTx Kind = "tx"
	// KindSession changes session settings that change results
	// (search_path, TIME ZONE, statement_timeout, role, …). Compared.
	KindSession Kind = "session"
	// KindHousekeeping is driver or pool chatter that can neither read nor
	// change the application's data: the settings drivers set for
	// themselves and known complete validation, session and metadata
	// queries (D35, D42).
	KindHousekeeping Kind = "housekeeping"
)

// driverSettingRE matches SET statements drivers and pools issue for
// their own purposes, and transaction characteristics (recorded on the
// transaction instead).
const driverSetting = `(?:extra_float_digits|application_name|client_encoding|datestyle|intervalstyle|bytea_output|client_min_messages)`

var driverSettingRE = regexp.MustCompile(`(?i)^(?:reset ` + driverSetting + `$|set (?:session |local )?` + driverSetting + `(?: *=| to ))`)

const transactionCharacteristic = `(?:isolation level (?:serializable|repeatable read|read committed|read uncommitted)|read (?:only|write))`

var transactionSettingRE = regexp.MustCompile(`(?i)^set (?:session characteristics as )?transaction ` + transactionCharacteristic + `(?: *,? ` + transactionCharacteristic + `)*$`)

var (
	lockRE      = regexp.MustCompile(`(?i)\bfor\s+(no\s+key\s+update|update|key\s+share|share)\b`)
	withWriteRE = regexp.MustCompile(`(?i)\b(insert|update|delete|merge)\b`)
	commentRE   = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\n]*`)
)

// These are complete query shapes, observed in driver/pool setup or
// explicitly supported by the oracle. A catalogue reference by itself
// says nothing about the other sources, functions, casts or CTEs in a
// query. To exempt a new form, review the entire statement.
var housekeepingQueries = map[string]bool{
	"select current_catalog":                                true,
	"select current_schema":                                 true,
	"select current_schema()":                               true,
	"select version()":                                      true,
	"show transaction isolation level":                      true,
	"select current_setting('transaction_isolation')":       true,
	"select typname from pg_catalog.pg_type where oid = $1": true,
	"select n.nspname = any(current_schemas(true)), n.nspname, t.typname from pg_catalog.pg_type t join pg_catalog.pg_namespace n on t.typnamespace = n.oid where t.oid = $1": true,
	"select typinput='pg_catalog.array_in'::regproc as is_array, typtype, typname, pg_type.oid from pg_catalog.pg_type left join (select ns.oid as nspoid, ns.nspname, r.r from pg_namespace as ns join ( select s.r, (current_schemas(false))[s.r] as nspname from generate_series(1, array_upper(current_schemas(false), 1)) as s(r) ) as r using ( nspname ) ) as sp on sp.nspoid = typnamespace where typname = $1 order by sp.r, pg_type.oid desc limit 1": true,
	"select t.oid, t.typname from pg_type t left join pg_type base_type on t.typelem = base_type.oid where t.oid = any($1)":                                                                  true,
	"with recursive sel(oid) as (select oid from pg_type where oid = $1 union select t.typelem from pg_type t join sel on sel.oid = t.oid) select typname from pg_type join sel using (oid)": true,
	"select table_name from information_schema.tables where table_schema = 'public'":                                                                                                         true,
}

// Recorded PostgreSQL JDBC type and schema metadata query shapes.
var driverMetadataQueries = func() map[string]bool {
	out := map[string]bool{}
	for _, sql := range []string{
		`SELECT * FROM (SELECT current_database() AS current_database, n.nspname,c.relname,a.attname,a.atttypid,a.attnotnull OR (t.typtype = 'd' AND t.typnotnull) AS attnotnull,a.atttypmod,a.attlen,t.typtypmod,row_number() OVER (PARTITION BY a.attrelid
		ORDER BY a.attnum) AS attnum, nullif(a.attidentity, '') as attidentity,nullif(a.attgenerated, '') as attgenerated,pg_catalog.pg_get_expr(def.adbin, def.adrelid) AS adsrc,dsc.description,t.typbasetype,t.typtype FROM pg_catalog.pg_namespace n
		JOIN pg_catalog.pg_class c ON (c.relnamespace = n.oid)
		JOIN pg_catalog.pg_attribute a ON (a.attrelid=c.oid)
		JOIN pg_catalog.pg_type t ON (a.atttypid = t.oid)
		LEFT JOIN pg_catalog.pg_attrdef def ON (a.attrelid=def.adrelid AND a.attnum = def.adnum)
		LEFT JOIN pg_catalog.pg_description dsc ON (c.oid=dsc.objoid AND a.attnum = dsc.objsubid)
		LEFT JOIN pg_catalog.pg_class dc ON (dc.oid=dsc.classoid AND dc.relname='pg_class')
		LEFT JOIN pg_catalog.pg_namespace dn ON (dc.relnamespace=dn.oid AND dn.nspname='pg_catalog')
		WHERE c.relkind in ('r','p','v','f','m') and a.attnum > 0 AND NOT a.attisdropped
		AND n.nspname LIKE $1
		AND c.relname LIKE $2) c
		WHERE true
		ORDER BY nspname,c.relname,attnum`,
		`SELECT current_database() AS "TABLE_CAT", n.nspname AS "TABLE_SCHEM", c.relname AS "TABLE_NAME",
		CASE n.nspname ~ '^pg_' OR n.nspname = 'information_schema'
		WHEN true THEN
		CASE
		WHEN n.nspname = 'pg_catalog' OR n.nspname = 'information_schema' THEN
		CASE c.relkind
		WHEN 'r' THEN 'SYSTEM TABLE'
		WHEN 'v' THEN 'SYSTEM VIEW'
		WHEN 'i' THEN 'SYSTEM INDEX' ELSE NULL END
		WHEN n.nspname = 'pg_toast' THEN
		CASE c.relkind
		WHEN 'r' THEN 'SYSTEM TOAST TABLE'
		WHEN 'i' THEN 'SYSTEM TOAST INDEX' ELSE NULL END ELSE
		CASE c.relkind
		WHEN 'r' THEN 'TEMPORARY TABLE'
		WHEN 'p' THEN 'TEMPORARY TABLE'
		WHEN 'i' THEN 'TEMPORARY INDEX'
		WHEN 'S' THEN 'TEMPORARY SEQUENCE'
		WHEN 'v' THEN 'TEMPORARY VIEW' ELSE NULL END END
		WHEN false THEN
		CASE c.relkind
		WHEN 'r' THEN 'TABLE'
		WHEN 'p' THEN 'PARTITIONED TABLE'
		WHEN 'i' THEN 'INDEX'
		WHEN 'P' then 'PARTITIONED INDEX'
		WHEN 'S' THEN 'SEQUENCE'
		WHEN 'v' THEN 'VIEW'
		WHEN 'c' THEN 'TYPE'
		WHEN 'f' THEN 'FOREIGN TABLE'
		WHEN 'm' THEN 'MATERIALIZED VIEW' ELSE NULL END ELSE NULL END AS "TABLE_TYPE", d.description AS "REMARKS", '' as "TYPE_CAT", '' as "TYPE_SCHEM", '' as "TYPE_NAME", '' AS "SELF_REFERENCING_COL_NAME", '' AS "REF_GENERATION" FROM pg_catalog.pg_namespace n, pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_description d ON (c.oid = d.objoid AND d.objsubid = 0 and d.classoid = 'pg_class'::regclass)
		WHERE c.relnamespace = n.oid
		AND c.relname LIKE $1
		ORDER BY "TABLE_TYPE","TABLE_SCHEM","TABLE_NAME"`,
		`SELECT pg_type.oid, typname FROM pg_catalog.pg_type
		LEFT JOIN (select ns.oid as nspoid, ns.nspname, r.r from pg_namespace as ns join ( select s.r, (current_schemas(false))[s.r] as nspname from generate_series(1, array_upper(current_schemas(false), 1)) as s(r) ) as r using ( nspname ) ) as sp ON sp.nspoid = typnamespace
		WHERE typname = $1
		ORDER BY sp.r, pg_type.oid DESC LIMIT 1`,
		`SELECT setting FROM pg_catalog.pg_settings
		WHERE name='default_transaction_isolation'`,
		`SELECT t.typarray, arr.typname FROM pg_catalog.pg_type t
		JOIN pg_catalog.pg_namespace n ON t.typnamespace = n.oid
		JOIN pg_catalog.pg_type arr ON arr.oid = t.typarray
		WHERE t.typname = $1 AND (n.nspname = $2 OR $3
		AND n.nspname = ANY (current_schemas(true)))
		ORDER BY t.oid DESC LIMIT 1`,
	} {
		out[strings.ToLower(Normalize(sql))] = true
	}
	return out
}()

// pgjdbc's getSQLKeywords(), which Hibernate's start calls (and a
// generated pool's start imitates), asks for the keywords missing from
// the driver's SQL:2003 list. Only that literal array varies in the
// otherwise fixed statement. Its content may be anything that cannot end
// the literal (no quote, no backslash): pgjdbc's list holds "end-exec",
// which an earlier pattern of keyword characters missed (J72).
var hibernateKeywordsRE = regexp.MustCompile(`^select string_agg\(word, ','\) from pg_catalog\.pg_get_keywords\(\) where word <> all \('\{[^'\\]*\}'::text\[\]\)$`)

var validationQueryRE = regexp.MustCompile(`^select 1( as [a-z_][a-z0-9_]*)?$`)

// Classify decides a statement's kind from its text and, when known, the
// command tag the server returned.
func Classify(sql, tag string) Kind {
	text := strings.TrimSpace(commentRE.ReplaceAllString(stripLiterals(sql), " "))
	text = strings.TrimRight(text, "; \t\n")
	if text == "" {
		return KindHousekeeping
	}
	word := strings.ToUpper(firstWord(text))
	switch word {
	case "BEGIN", "START", "COMMIT", "END", "ROLLBACK", "ABORT", "SAVEPOINT", "RELEASE":
		return KindTx
	case "PREPARE":
		if strings.HasPrefix(strings.ToUpper(Normalize(text)), "PREPARE TRANSACTION") {
			return KindTx
		}
	case "SET", "RESET":
		normalized := Normalize(sql)
		if driverSettingRE.MatchString(normalized) || transactionSettingRE.MatchString(normalized) {
			return KindHousekeeping
		}
		return KindSession
	case "DISCARD", "DEALLOCATE":
		return KindSession
	case "LISTEN", "UNLISTEN", "NOTIFY":
		return KindWrite
	}
	verb := strings.ToUpper(firstWord(tag))
	if verb == "" {
		verb = word
	}
	switch verb {
	case "INSERT", "UPDATE", "DELETE", "MERGE", "COPY", "TRUNCATE", "CALL", "DO":
		return KindWrite
	case "CREATE", "ALTER", "DROP", "COMMENT", "GRANT", "REVOKE":
		return KindDDL
	}
	if word == "WITH" && withWriteRE.MatchString(text) {
		return KindWrite
	}
	if lockRE.MatchString(text) {
		return KindLock
	}
	key := strings.ToLower(Normalize(sql))
	if housekeepingQueries[key] || driverMetadataQueries[key] || validationQueryRE.MatchString(key) || hibernateKeywordsRE.MatchString(key) {
		return KindHousekeeping
	}
	return KindRead
}

// stripLiterals empties single-quoted string literals, so their contents
// cannot look like keywords.
func stripLiterals(sql string) string {
	var b strings.Builder
	in := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if ch == '\'' {
			if in && i+1 < len(sql) && sql[i+1] == '\'' {
				i++ // doubled quote inside a literal
				continue
			}
			in = !in
			b.WriteByte(ch)
			continue
		}
		if !in {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// Normalize collapses runs of white space outside quoted text and strips
// a trailing semicolon, so formatting differences do not count.
func Normalize(sql string) string {
	var b strings.Builder
	space := false
	var quote byte
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if quote != 0 {
			b.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			quote = ch
			b.WriteByte(ch)
		case ' ', '\t', '\n', '\r', '\f':
			space = true
		default:
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteByte(ch)
		}
	}
	return strings.TrimRight(strings.TrimSpace(b.String()), "; ")
}

// Describer returns the server's parameter types for a statement, given
// the types the driver declared (0 where it declared none). It returns
// nil when the statement cannot be described.
type Describer func(sql string, declared []uint32) []uint32

// CanonicalParams gives a statement's bind values in canonical form. A
// parameter the driver sent without a type (pgjdbc does this for
// timestamps and setObject) takes the type the server infers. A value
// that cannot be canonicalised is an error naming its type.
func CanonicalParams(st *Statement, describe Describer, cat pgval.Catalog) ([]string, error) {
	if len(st.Params) == 0 {
		return nil, nil
	}
	oids := st.ParamOIDs
	for _, o := range oids {
		if o == 0 && describe != nil && st.SQL != "" {
			if d := describe(st.SQL, oids); len(d) == len(oids) {
				oids = d
			}
			break
		}
	}
	out := make([]string, len(st.Params))
	for i, p := range st.Params {
		var oid uint32
		if i < len(oids) {
			oid = oids[i]
		}
		v, err := pgval.Decode(cat, oid, p.Format, p.Data, p.Null)
		if err != nil {
			return nil, fmt.Errorf("parameter $%d of %q: %w", i+1, Normalize(st.SQL), err)
		}
		out[i] = v
	}
	return out, nil
}

// SplitStatements splits a simple-query string into its statements, the
// way the server does: on semicolons outside quotes ('…' with ”
// escapes, E'…' with backslash escapes, "…" identifiers, $tag$…$tag$
// bodies) and comments (-- and nested /* */). Parts that hold only white
// space or comments are dropped; the server answers nothing for them.
func SplitStatements(sql string) []string {
	var out []string
	start := 0
	emit := func(end int) {
		part := strings.TrimSpace(sql[start:end])
		if strings.TrimSpace(commentRE.ReplaceAllString(part, " ")) != "" {
			out = append(out, part)
		}
	}
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case c == '\'':
			escapes := i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i < 2 || !isIdent(sql[i-2]))
			i++
			for i < len(sql) {
				if escapes && sql[i] == '\\' {
					i += 2
					continue
				}
				if sql[i] == '\'' {
					if i+1 < len(sql) && sql[i+1] == '\'' {
						i += 2
						continue
					}
					break
				}
				i++
			}
		case c == '"':
			i++
			for i < len(sql) && sql[i] != '"' {
				i++
			}
		case c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(sql) && sql[i+1] == '*':
			depth := 0
			for i < len(sql) {
				if i+1 < len(sql) && sql[i] == '/' && sql[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				if i+1 < len(sql) && sql[i] == '*' && sql[i+1] == '/' {
					depth--
					i += 2
					if depth == 0 {
						i--
						break
					}
					continue
				}
				i++
			}
		case c == '$' && (i == 0 || !isIdent(sql[i-1])):
			j := i + 1
			for j < len(sql) && isIdent(sql[j]) && !(sql[j] >= '0' && sql[j] <= '9' && j == i+1) {
				j++
			}
			if j < len(sql) && sql[j] == '$' {
				tag := sql[i : j+1]
				if k := strings.Index(sql[j+1:], tag); k >= 0 {
					i = j + 1 + k + len(tag) - 1
				} else {
					i = len(sql)
				}
			}
		case c == ';':
			emit(i)
			start = i + 1
		}
	}
	if start < len(sql) {
		emit(len(sql))
	}
	return out
}

func isIdent(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
