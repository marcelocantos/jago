// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc

import (
	"strconv"

	"github.com/marcelocantos/jago/rt/java"
)

// The part of java.sql.DatabaseMetaData that Spring's table metadata
// providers ask pgjdbc for (PgDatabaseMetaData). getTables and
// getColumns each send one query, whose text is pgjdbc's, character for
// character, with the patterns as string parameters; the first
// getColumns on a physical connection is preceded by the driver's
// "select current_catalog". Fixtures: jdbc/pilot-owner-save,
// jdbc/insert-metadata, jdbc/insert-surface.

// tableRef is one row of getTables.
type tableRef struct {
	catalog, schema, table string
}

// tableColumn is what Spring reads of one row of getColumns.
type tableColumn struct {
	name     string
	sqlType  int32
	nullable bool
}

const metaTablesSelect = `SELECT current_database() AS "TABLE_CAT", n.nspname AS "TABLE_SCHEM", c.relname AS "TABLE_NAME", ` +
	` CASE n.nspname ~ '^pg_' OR n.nspname = 'information_schema' ` +
	` WHEN true THEN CASE ` +
	` WHEN n.nspname = 'pg_catalog' OR n.nspname = 'information_schema' THEN CASE c.relkind ` +
	`  WHEN 'r' THEN 'SYSTEM TABLE' ` +
	`  WHEN 'v' THEN 'SYSTEM VIEW' ` +
	`  WHEN 'i' THEN 'SYSTEM INDEX' ` +
	`  ELSE NULL ` +
	`  END ` +
	` WHEN n.nspname = 'pg_toast' THEN CASE c.relkind ` +
	`  WHEN 'r' THEN 'SYSTEM TOAST TABLE' ` +
	`  WHEN 'i' THEN 'SYSTEM TOAST INDEX' ` +
	`  ELSE NULL ` +
	`  END ` +
	` ELSE CASE c.relkind ` +
	`  WHEN 'r' THEN 'TEMPORARY TABLE' ` +
	`  WHEN 'p' THEN 'TEMPORARY TABLE' ` +
	`  WHEN 'i' THEN 'TEMPORARY INDEX' ` +
	`  WHEN 'S' THEN 'TEMPORARY SEQUENCE' ` +
	`  WHEN 'v' THEN 'TEMPORARY VIEW' ` +
	`  ELSE NULL ` +
	`  END ` +
	` END ` +
	` WHEN false THEN CASE c.relkind ` +
	` WHEN 'r' THEN 'TABLE' ` +
	` WHEN 'p' THEN 'PARTITIONED TABLE' ` +
	` WHEN 'i' THEN 'INDEX' ` +
	` WHEN 'P' then 'PARTITIONED INDEX' ` +
	` WHEN 'S' THEN 'SEQUENCE' ` +
	` WHEN 'v' THEN 'VIEW' ` +
	` WHEN 'c' THEN 'TYPE' ` +
	` WHEN 'f' THEN 'FOREIGN TABLE' ` +
	` WHEN 'm' THEN 'MATERIALIZED VIEW' ` +
	` ELSE NULL ` +
	` END ` +
	` ELSE NULL ` +
	` END ` +
	` AS "TABLE_TYPE", d.description AS "REMARKS", ` +
	` '' as "TYPE_CAT", '' as "TYPE_SCHEM", '' as "TYPE_NAME", ` +
	`'' AS "SELF_REFERENCING_COL_NAME", '' AS "REF_GENERATION" ` +
	` FROM pg_catalog.pg_namespace n, pg_catalog.pg_class c ` +
	` LEFT JOIN pg_catalog.pg_description d ON (c.oid = d.objoid AND d.objsubid = 0  and d.classoid = 'pg_class'::regclass) ` +
	` WHERE c.relnamespace = n.oid `

const metaColumnsSelect = `SELECT * FROM (` +
	`SELECT current_database() AS current_database, n.nspname,c.relname,a.attname,a.atttypid,a.attnotnull ` +
	` OR (t.typtype = 'd' AND t.typnotnull) AS attnotnull,a.atttypmod,a.attlen,t.typtypmod,` +
	`row_number() OVER (PARTITION BY a.attrelid ORDER BY a.attnum) AS attnum, ` +
	`nullif(a.attidentity, '') as attidentity,` +
	`nullif(a.attgenerated, '') as attgenerated,` +
	`pg_catalog.pg_get_expr(def.adbin, def.adrelid) AS adsrc,dsc.description,t.typbasetype,t.typtype ` +
	` FROM pg_catalog.pg_namespace n ` +
	` JOIN pg_catalog.pg_class c ON (c.relnamespace = n.oid) ` +
	` JOIN pg_catalog.pg_attribute a ON (a.attrelid=c.oid) ` +
	` JOIN pg_catalog.pg_type t ON (a.atttypid = t.oid) ` +
	` LEFT JOIN pg_catalog.pg_attrdef def ON (a.attrelid=def.adrelid AND a.attnum = def.adnum) ` +
	` LEFT JOIN pg_catalog.pg_description dsc ON (c.oid=dsc.objoid AND a.attnum = dsc.objsubid) ` +
	` LEFT JOIN pg_catalog.pg_class dc ON (dc.oid=dsc.classoid AND dc.relname='pg_class') ` +
	` LEFT JOIN pg_catalog.pg_namespace dn ON (dc.relnamespace=dn.oid AND dn.nspname='pg_catalog') ` +
	` WHERE c.relkind in ('r','p','v','f','m') and a.attnum > 0 AND NOT a.attisdropped `

// catalogName is PgConnection.getCatalog: asked of the server once per
// physical connection.
func (c *Connection) catalogName() string {
	if name, ok := c.pc.Catalog(); ok {
		return name
	}
	st := c.CreateStatement()
	defer st.Close()
	rs := st.ExecuteQuery("select current_catalog")
	name := java.NullString
	if rs.Next() {
		name = rs.GetString(1)
	}
	c.pc.SetCatalog(name)
	return name
}

// metaTables is DatabaseMetaData.getTables(catalog, schemaPattern,
// tableNamePattern, null): the tables whose names match, in every
// schema or in those matching the pattern. A pattern that is
// java.NullString is absent; a catalog other than the connection's
// database gives no rows without a query.
func (c *Connection) metaTables(catalog, schemaPattern, tablePattern string) []tableRef {
	if catalog != java.NullString && catalog != c.catalogName() {
		return nil
	}
	sql := metaTablesSelect
	var args []string
	if schemaPattern != java.NullString {
		sql += " AND n.nspname LIKE ?"
		args = append(args, schemaPattern)
	}
	if tablePattern != java.NullString {
		sql += " AND c.relname LIKE ?"
		args = append(args, tablePattern)
	}
	sql += ` ORDER BY "TABLE_TYPE","TABLE_SCHEM","TABLE_NAME" `
	ps := c.PrepareStatement(sql)
	defer ps.Close()
	for i, arg := range args {
		ps.SetString(int32(i+1), arg)
	}
	rs := ps.ExecuteQuery()
	var out []tableRef
	for rs.Next() {
		out = append(out, tableRef{catalog: rs.GetString(1), schema: rs.GetString(2), table: rs.GetString(3)})
	}
	return out
}

// metaColumns is DatabaseMetaData.getColumns(catalog, schemaPattern,
// tableNamePattern, null), reduced to the columns Spring reads:
// COLUMN_NAME, DATA_TYPE and NULLABLE.
func (c *Connection) metaColumns(catalog, schemaPattern, tablePattern string) []tableColumn {
	current := c.catalogName()
	if catalog != java.NullString && catalog != current {
		return nil
	}
	sql := metaColumnsSelect
	var args []string
	if schemaPattern != java.NullString {
		sql += " AND n.nspname LIKE ?"
		args = append(args, schemaPattern)
	}
	if tablePattern != java.NullString {
		sql += " AND c.relname LIKE ?"
		args = append(args, tablePattern)
	}
	sql += ") c WHERE true  ORDER BY nspname,c.relname,attnum "
	ps := c.PrepareStatement(sql)
	defer ps.Close()
	for i, arg := range args {
		ps.SetString(int32(i+1), arg)
	}
	rs := ps.ExecuteQuery()
	var out []tableColumn
	for rs.Next() {
		oid := uint32(rs.GetLongL("atttypid"))
		col := tableColumn{name: rs.GetStringL("attname"), nullable: !rs.GetBooleanL("attnotnull")}
		switch rs.GetStringL("typtype") {
		case "c":
			col.sqlType = TypesStruct
		case "d":
			col.sqlType = TypesDistinct
		case "e":
			col.sqlType = TypesVarchar
		default:
			col.sqlType = c.sqlTypeOf(oid)
		}
		out = append(out, col)
	}
	return out
}

// sqlTypeOf is TypeInfoCache.getSQLType: the java.sql.Types code of a
// type by its OID, from the driver's table or, for a type it does not
// know, from the catalogue.
func (c *Connection) sqlTypeOf(oid uint32) int32 {
	if info, ok := typeInfos[oid]; ok {
		return info.sqlType
	}
	if oid == 705 {
		return TypesOther
	}
	return c.ds.lookupType(c, oid).sqlType
}

// identifiers of DatabaseMetaData that need no query.
const (
	metaProductName         = "PostgreSQL"
	metaIdentifierQuote     = `"`
	metaStoresLowerCase     = true
	metaStoresUpperCase     = false
	metaSupportsGeneratedKs = true
)

func itoa(n int) string { return strconv.Itoa(n) }
