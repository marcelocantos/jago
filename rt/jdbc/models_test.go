// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// modelTypes are the Go types the model files name (as a value type or
// as an embed struct), for looking up the methods their templates
// call. A model entry that names a type missing here fails the test,
// so the table stays complete.
var modelTypes = map[string]reflect.Type{}

func modelType[T any]() {
	t := reflect.TypeFor[T]()
	name := t.String()
	modelTypes[name] = t
	if t.Kind() == reflect.Pointer {
		// An embed entry names the struct; its methods are the
		// pointer's.
		modelTypes[strings.TrimPrefix(name, "*")] = t
	}
}

func init() {
	modelType[*jdbc.Template]()
	modelType[*jdbc.NamedTemplate]()
	modelType[*jdbc.Client]()
	modelType[*jdbc.StatementSpec]()
	modelType[*jdbc.ResultQuerySpec]()
	modelType[*jdbc.MappedQuerySpec]()
	modelType[*jdbc.DataSource]()
	modelType[*jdbc.Connection]()
	modelType[*jdbc.Statement]()
	modelType[*jdbc.PreparedStatement]()
	modelType[*jdbc.ResultSet]()
	modelType[*jdbc.ResultSetMetaData]()
	modelType[*jdbc.Timestamp]()
	modelType[*jdbc.Date]()
	modelType[*jdbc.Time]()
	modelType[*jdbc.PGobject]()
	modelType[*jdbc.KeyHolder]()
	modelType[*jdbc.SqlParameterValue]()
	modelType[*jdbc.MapSqlParameterSource]()
	modelType[*jdbc.BeanPropertySqlParameterSource]()
	modelType[jdbc.SqlParameterSource]()
	modelType[*jdbc.Sort]()
	modelType[*jdbc.PageRequest]()
	modelType[*jdbc.PageImpl]()
	modelType[jdbc.Pageable]()
	modelType[jdbc.Page]()
	modelType[*tx.Manager]()
	modelType[*tx.Definition]()
	modelType[*tx.Status]()
	modelType[*tx.Template]()

	modelType[*jdbc.SQLException]()
	modelType[*jdbc.BatchUpdateException]()
	modelType[*jdbc.SQLTransientException]()
	modelType[*jdbc.SQLTransientConnectionException]()
	modelType[*jdbc.SQLNonTransientException]()
	modelType[*jdbc.SQLFeatureNotSupportedException]()
	modelType[*jdbc.PSQLException]()
	modelType[*jdbc.ConversionFailedException]()
	modelType[*jdbc.BadSqlGrammarException]()
	modelType[*jdbc.UncategorizedSQLException]()
	modelType[*jdbc.CannotGetJdbcConnectionException]()
	modelType[*jdbc.IncorrectResultSetColumnCountException]()
	modelType[*jdbc.InvalidResultSetAccessException]()
	modelType[*tx.NestedRuntimeException]()
	modelType[*tx.TransactionException]()
	modelType[*tx.CannotCreateTransactionException]()
	modelType[*tx.TransactionUsageException]()
	modelType[*tx.IllegalTransactionStateException]()
	modelType[*tx.NoTransactionException]()
	modelType[*tx.InvalidTimeoutException]()
	modelType[*tx.InvalidIsolationLevelException]()
	modelType[*tx.NestedTransactionNotSupportedException]()
	modelType[*tx.UnexpectedRollbackException]()
	modelType[*tx.TransactionTimedOutException]()
	modelType[*tx.TransactionSystemException]()
	modelType[*dao.DataAccessException]()
	modelType[*dao.NonTransientDataAccessException]()
	modelType[*dao.TransientDataAccessException]()
	modelType[*dao.RecoverableDataAccessException]()
	modelType[*dao.CleanupFailureDataAccessException]()
	modelType[*dao.DataIntegrityViolationException]()
	modelType[*dao.DuplicateKeyException]()
	modelType[*dao.DataRetrievalFailureException]()
	modelType[*dao.IncorrectResultSizeDataAccessException]()
	modelType[*dao.EmptyResultDataAccessException]()
	modelType[*dao.InvalidDataAccessApiUsageException]()
	modelType[*dao.InvalidDataAccessResourceUsageException]()
	modelType[*dao.IncorrectUpdateSemanticsDataAccessException]()
	modelType[*dao.TypeMismatchDataAccessException]()
	modelType[*dao.NonTransientDataAccessResourceException]()
	modelType[*dao.DataAccessResourceFailureException]()
	modelType[*dao.PermissionDeniedDataAccessException]()
	modelType[*dao.UncategorizedDataAccessException]()
	modelType[*dao.ConcurrencyFailureException]()
	modelType[*dao.OptimisticLockingFailureException]()
	modelType[*dao.PessimisticLockingFailureException]()
	modelType[*dao.CannotAcquireLockException]()
	modelType[*dao.CannotSerializeTransactionException]()
	modelType[*dao.DeadlockLoserDataAccessException]()
	modelType[*dao.QueryTimeoutException]()
	modelType[*dao.TransientDataAccessResourceException]()
	modelType[*jdbc.SimpleJdbcInsert]()
	modelType[*jdbc.BeanPropertyMapper]()
	modelType[*jdbc.AggregatedBatchUpdateException]()
	modelType[*jdbc.SqlInitializer]()
}

// packageNames collects the package-level names of a pack directory:
// what a template's pkg.Name can refer to.
func packageNames(t *testing.T, dir string) map[string]bool {
	t.Helper()
	names := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					names[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							names[n.Name] = true
						}
					case *ast.TypeSpec:
						names[s.Name.Name] = true
					}
				}
			}
		}
	}
	return names
}

// TestModelTemplates checks that the model files of the two packs call
// only what exists: every method a template names is a method of the
// Go type the entry gives, every pkg.Name is declared in that pack,
// every embed struct has the init methods its constructors name, and
// every bean and condition expression names something real.
func TestModelTemplates(t *testing.T) {
	models := filepath.Join("..", "..", "packs", "models")
	if _, err := os.Stat(models); err != nil {
		t.Skip("the model files are not next to this copy of the pack")
	}
	pkgNames := map[string]map[string]bool{
		"jdbc": packageNames(t, "."),
		"tx":   packageNames(t, filepath.Join("..", "tx")),
		"dao":  packageNames(t, filepath.Join("..", "tx", "dao")),
	}
	qualified := regexp.MustCompile(`\b(jdbc|tx|dao)\.([A-Za-z_][A-Za-z0-9_]*)`)
	recvCall := regexp.MustCompile(`\$recv(?:\.As_[A-Za-z]+\(\))?\.([A-Za-z_][A-Za-z0-9_]*)\(`)
	bare := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	type member struct {
		Go string `yaml:"go"`
	}
	type entry struct {
		Go      string            `yaml:"go"`
		Embed   string            `yaml:"embed"`
		Members map[string]member `yaml:"members"`
	}
	type bean struct {
		Type   string `yaml:"type"`
		GoType string `yaml:"go_type"`
		Go     string `yaml:"go"`
		Close  string `yaml:"close"`
	}
	type file struct {
		Types      map[string]entry  `yaml:"types"`
		Beans      []bean            `yaml:"beans"`
		Conditions map[string]string `yaml:"conditions"`
	}
	checkQualified := func(where, expr string) {
		for _, m := range qualified.FindAllStringSubmatch(expr, -1) {
			if !pkgNames[m[1]][m[2]] {
				t.Errorf("%s: %s.%s is not declared in the pack", where, m[1], m[2])
			}
		}
	}
	members := 0
	for _, name := range []string{"spring-jdbc.yaml", "spring-tx.yaml", "spring-data.yaml"} {
		data, err := os.ReadFile(filepath.Join(models, name))
		if err != nil {
			t.Fatal(err)
		}
		var f file
		if err := yaml.Unmarshal(data, &f); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for typeName, e := range f.Types {
			where := name + " " + typeName
			checkQualified(where, e.Go)
			checkQualified(where, e.Embed)
			// The receiver whose methods the templates call: the embed
			// struct of an exception class, the Go type of a value
			// class. Func types and interfaces implemented by
			// application classes have none.
			var recv reflect.Type
			switch {
			case e.Embed != "":
				if recv = modelTypes[e.Embed]; recv == nil {
					t.Errorf("%s: embed %s is not in the test's table", where, e.Embed)
					continue
				}
			case strings.HasPrefix(e.Go, "*") || e.Go == "jdbc.SqlParameterSource" || e.Go == "jdbc.Pageable" || e.Go == "jdbc.Page":
				if recv = modelTypes[e.Go]; recv == nil {
					t.Errorf("%s: Go type %s is not in the test's table", where, e.Go)
					continue
				}
			}
			for key, m := range e.Members {
				members++
				mwhere := where + " " + key
				checkQualified(mwhere, m.Go)
				var methods []string
				if bare.MatchString(m.Go) {
					methods = append(methods, m.Go)
				}
				for _, c := range recvCall.FindAllStringSubmatch(m.Go, -1) {
					methods = append(methods, c[1])
				}
				for _, method := range methods {
					if recv == nil {
						continue
					}
					if _, ok := recv.MethodByName(method); !ok {
						t.Errorf("%s: %s has no method %s", mwhere, recv, method)
					}
				}
			}
		}
		for _, b := range f.Beans {
			where := name + " bean " + b.Type
			checkQualified(where, b.Go)
			checkQualified(where, b.GoType)
			if typ := modelTypes[b.GoType]; typ == nil {
				t.Errorf("%s: Go type %s is not in the test's table", where, b.GoType)
			} else if b.Close != "" {
				if _, ok := typ.MethodByName(b.Close); !ok {
					t.Errorf("%s: %s has no method %s", where, typ, b.Close)
				}
			}
		}
		for class, expr := range f.Conditions {
			checkQualified(name+" condition "+class, expr)
		}
	}
	if members < 300 {
		t.Errorf("only %d members were checked; the model files did not load as expected", members)
	}
}
