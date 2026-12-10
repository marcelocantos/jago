package jdbc_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/tx"
	"github.com/marcelocantos/jago/rt/tx/dao"
	"github.com/marcelocantos/jago/rt/wiring"
)

func splitJVMDesc(desc string) (params []string, ret string, isMethod bool) {
	if !strings.HasPrefix(desc, "(") {
		return nil, desc, false
	}
	closeIdx := strings.IndexByte(desc, ')')
	if closeIdx < 0 {
		return nil, "", false
	}
	body := desc[1:closeIdx]
	ret = desc[closeIdx+1:]
	i := 0
	for i < len(body) {
		start := i
		for i < len(body) && body[i] == '[' {
			i++
		}
		if body[i] == 'L' {
			semi := strings.IndexByte(body[i:], ';')
			i += semi + 1
		} else {
			i++
		}
		params = append(params, body[start:i])
	}
	return params, ret, true
}

func TestReviewDeepModelAudit(t *testing.T) {
	modelsDir := filepath.Join("..", "..", "packs", "models")
	if _, err := os.Stat(modelsDir); err != nil {
		// In scratch, point back to main repo models
		modelsDir = "/Users/marcelo/work/github.com/marcelocantos/jago/packs/models"
	}

	// All exported package-level functions & constants referenced by templates
	pkgSyms := map[string]any{
		"jdbc.NewDataSource":                   jdbc.NewDataSource,
		"jdbc.NewTemplate":                     jdbc.NewTemplate,
		"jdbc.NewTemplateFromEnv":              jdbc.NewTemplateFromEnv,
		"jdbc.NewNamedTemplate":                jdbc.NewNamedTemplate,
		"jdbc.NewNamedTemplateDataSource":      jdbc.NewNamedTemplateDataSource,
		"jdbc.NewClient":                       jdbc.NewClient,
		"jdbc.NewClientDataSource":             jdbc.NewClientDataSource,
		"jdbc.NewClientNamed":                  jdbc.NewClientNamed,
		"jdbc.NewTransactionManager":           jdbc.NewTransactionManager,
		"jdbc.SingleColumnRowMapper":           jdbc.SingleColumnRowMapper,
		"jdbc.ColumnMapRowMapper":              jdbc.ColumnMapRowMapper,
		"jdbc.SimplePropertyRowMapper":         jdbc.SimplePropertyRowMapper,
		"jdbc.NewSqlParameterValue":            jdbc.NewSqlParameterValue,
		"jdbc.NewSqlParameterValueScale":       jdbc.NewSqlParameterValueScale,
		"jdbc.NewMapSqlParameterSource":        jdbc.NewMapSqlParameterSource,
		"jdbc.NewMapSqlParameterSourceValue":   jdbc.NewMapSqlParameterSourceValue,
		"jdbc.NewMapSqlParameterSourceMap":     jdbc.NewMapSqlParameterSourceMap,
		"jdbc.NewBeanPropertySqlParameterSource": jdbc.NewBeanPropertySqlParameterSource,
		"jdbc.NewKeyHolder":                    jdbc.NewKeyHolder,
		"jdbc.NewTimestamp":                    jdbc.NewTimestamp,
		"jdbc.TimestampValueOf":                jdbc.TimestampValueOf,
		"jdbc.TimestampValueOfLocalDateTime":   jdbc.TimestampValueOfLocalDateTime,
		"jdbc.TimestampFrom":                   jdbc.TimestampFrom,
		"jdbc.NewDate":                         jdbc.NewDate,
		"jdbc.DateValueOf":                     jdbc.DateValueOf,
		"jdbc.DateValueOfLocalDate":            jdbc.DateValueOfLocalDate,
		"jdbc.NewTime":                         jdbc.NewTime,
		"jdbc.TimeValueOf":                     jdbc.TimeValueOf,
		"jdbc.NewPGobject":                     jdbc.NewPGobject,
		"jdbc.PooledDataSourceCondition":       jdbc.PooledDataSourceCondition,
		"jdbc.EmbeddedDatabaseCondition":       jdbc.EmbeddedDatabaseCondition,
		"jdbc.SqlInitializationModeCondition":  jdbc.SqlInitializationModeCondition,
		"tx.NewDefinition":                     tx.NewDefinition,
		"tx.NewDefinitionWithPropagation":      tx.NewDefinitionWithPropagation,
		"tx.NewDefinitionCopy":                 tx.NewDefinitionCopy,
		"tx.NewTemplate":                       tx.NewTemplate,
		"tx.NewTemplateWithDefinition":         tx.NewTemplateWithDefinition,
		"tx.IsActualTransactionActive":         tx.IsActualTransactionActive,
		"tx.IsSynchronizationActive":           tx.IsSynchronizationActive,
		"tx.IsCurrentTransactionReadOnly":      tx.IsCurrentTransactionReadOnly,
		"tx.GetCurrentTransactionName":         tx.GetCurrentTransactionName,
		"tx.GetCurrentTransactionIsolationLevel": tx.GetCurrentTransactionIsolationLevel,
		"tx.RegisterSynchronization":           tx.RegisterSynchronization,
		"tx.GetSynchronizations":               tx.GetSynchronizations,
		"tx.CurrentTransactionStatus":          tx.CurrentTransactionStatus,
	}

	threadType := reflect.TypeFor[*java.Thread]()
	condType := reflect.TypeFor[wiring.CustomCondition]()
	errType := reflect.TypeFor[error]()

	type member struct {
		Go      string `yaml:"go"`
		Thread  bool   `yaml:"thread"`
		Dynamic []int  `yaml:"dynamic"`
	}
	type entry struct {
		Go         string            `yaml:"go"`
		Embed      string            `yaml:"embed"`
		Supers     []string          `yaml:"supers"`
		AllMembers bool              `yaml:"all_members"`
		Members    map[string]member `yaml:"members"`
	}
	type bean struct {
		Type     string `yaml:"type"`
		GoType   string `yaml:"go_type"`
		Go       string `yaml:"go"`
		Fallible bool   `yaml:"fallible"`
		Close    string `yaml:"close"`
	}
	type modelFile struct {
		Pack       string            `yaml:"pack"`
		Types      map[string]entry  `yaml:"types"`
		Beans      []bean            `yaml:"beans"`
		Conditions map[string]string `yaml:"conditions"`
	}

	bareIdent := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	funcCallRe := regexp.MustCompile(`^((?:jdbc|tx|dao)\.[A-Za-z_][A-Za-z0-9_]*)\((.*)\)$`)
	recvMethodRe := regexp.MustCompile(`^\$recv(?:\.(As_[A-Za-z_]+)\(\))?\.([A-Za-z_][A-Za-z0-9_]*)\((.*)\)$`)

	issues := 0
	report := func(format string, args ...any) {
		issues++
		t.Logf("[ISSUE] "+format, args...)
	}

	for _, fname := range []string{"spring-jdbc.yaml", "spring-tx.yaml"} {
		data, err := os.ReadFile(filepath.Join(modelsDir, fname))
		if err != nil {
			t.Fatal(err)
		}
		var mf modelFile
		if err := yaml.Unmarshal(data, &mf); err != nil {
			t.Fatal(err)
		}

		// 1. Check conditions signatures
		for cname, expr := range mf.Conditions {
			sym, ok := pkgSyms[expr]
			if !ok {
				report("%s condition %s: %s not found in pkgSyms", fname, cname, expr)
				continue
			}
			rt := reflect.TypeOf(sym)
			if !rt.AssignableTo(condType) {
				report("%s condition %s: %s has type %v, want %v", fname, cname, expr, rt, condType)
			}
		}

		// 2. Check beans constructors, fallible, go_type, close
		for _, b := range mf.Beans {
			m := funcCallRe.FindStringSubmatch(b.Go)
			if m == nil {
				report("%s bean %s: cannot parse go expr %q", fname, b.Type, b.Go)
				continue
			}
			sym, ok := pkgSyms[m[1]]
			if !ok {
				report("%s bean %s: func %s not found", fname, b.Type, m[1])
				continue
			}
			ft := reflect.TypeOf(sym)
			wantOut := 1
			if b.Fallible {
				wantOut = 2
			}
			if ft.NumOut() != wantOut {
				report("%s bean %s: %s returns %d values, fallible=%v expects %d", fname, b.Type, m[1], ft.NumOut(), b.Fallible, wantOut)
			} else if b.Fallible && !ft.Out(1).Implements(errType) {
				report("%s bean %s: %s 2nd return %v is not error", fname, b.Type, m[1], ft.Out(1))
			}
			wantGoType := modelTypes[b.GoType]
			if wantGoType == nil {
				report("%s bean %s: unknown go_type %s", fname, b.Type, b.GoType)
			} else if ft.NumOut() >= 1 && ft.Out(0) != wantGoType {
				report("%s bean %s: %s returns %v, go_type is %v", fname, b.Type, m[1], ft.Out(0), wantGoType)
			}
		}

		// 3. Check every member of every type
		for tname, e := range mf.Types {
			var recv reflect.Type
			switch {
			case e.Embed != "":
				recv = modelTypes[e.Embed]
			case strings.HasPrefix(e.Go, "*") || e.Go == "jdbc.SqlParameterSource":
				recv = modelTypes[e.Go]
			}
			for mkey, m := range e.Members {
				where := fmt.Sprintf("%s %s.%s", fname, tname, mkey)
				paren := strings.IndexByte(mkey, '(')
				if paren < 0 {
					// Field/constant
					continue
				}
				mname := mkey[:paren]
				jparams, jret, _ := splitJVMDesc(mkey[paren:])
				isCtor := mname == "<init>"

				// Check $recv.As_X().Method(...)
				if rm := recvMethodRe.FindStringSubmatch(m.Go); rm != nil {
					asMethod, methName, argStr := rm[1], rm[2], rm[3]
					if recv == nil {
						report("%s: template %q has no receiver type", where, m.Go)
						continue
					}
					targetType := recv
					if asMethod != "" {
						am, ok := recv.MethodByName(asMethod)
						if !ok {
							report("%s: %v has no method %s", where, recv, asMethod)
							continue
						}
						targetType = am.Type.Out(0)
					}
					gm, ok := targetType.MethodByName(methName)
					if !ok {
						report("%s: %v has no method %s", where, targetType, methName)
						continue
					}
					goParams := gm.Type.NumIn() - 1
					if targetType.Kind() == reflect.Interface {
						goParams = gm.Type.NumIn()
					}
					// Check thread: true vs *java.Thread
					hasThreadParam := false
					if goParams > 0 {
						firstIdx := 1
						if targetType.Kind() == reflect.Interface {
							firstIdx = 0
						}
						hasThreadParam = gm.Type.In(firstIdx) == threadType
					}
					if hasThreadParam != m.Thread {
						report("%s: template %q thread=%v but Go method %s first param isThread=%v", where, m.Go, m.Thread, methName, hasThreadParam)
					}
					if strings.Contains(argStr, "$th") && !m.Thread {
						report("%s: template %q uses $th without thread: true", where, m.Go)
					}
					if !strings.Contains(argStr, "$th") && m.Thread {
						report("%s: template %q has thread: true without $th", where, m.Go)
					}
					// Check return void vs non-void
					if !isCtor {
						if jret == "V" && gm.Type.NumOut() != 0 {
							report("%s: JVM returns void, Go method %s returns %d values", where, methName, gm.Type.NumOut())
						}
						if jret != "V" && gm.Type.NumOut() == 0 {
							report("%s: JVM returns %s, Go method %s returns void", where, jret, methName)
						}
					}
					continue
				}

				// Check bare method shorthand
				if bareIdent.MatchString(m.Go) {
					if recv == nil {
						// Interface implemented by app class (BatchPreparedStatementSetter, TransactionSynchronization)
						continue
					}
					gm, ok := recv.MethodByName(m.Go)
					if !ok {
						report("%s: %v has no method %s", where, recv, m.Go)
						continue
					}
					paramStart := 1
					if recv.Kind() == reflect.Interface {
						paramStart = 0
					}
					goParams := gm.Type.NumIn() - paramStart
					hasThreadParam := goParams > 0 && gm.Type.In(paramStart) == threadType
					if hasThreadParam != m.Thread {
						report("%s: bare method %s has thread=%v, but Go first param isThread=%v", where, m.Go, m.Thread, hasThreadParam)
					}
					wantGoParams := len(jparams)
					if m.Thread {
						wantGoParams++
					}
					if goParams != wantGoParams {
						report("%s: bare method %s takes %d Go params, JVM has %d (+thread=%v -> want %d)", where, m.Go, goParams, len(jparams), m.Thread, wantGoParams)
					}
					if !isCtor {
						if jret == "V" && gm.Type.NumOut() != 0 {
							report("%s: JVM returns void, Go method %s returns %d values", where, m.Go, gm.Type.NumOut())
						}
						if jret != "V" && gm.Type.NumOut() == 0 {
							report("%s: JVM returns %s, Go method %s returns void", where, jret, methNameIf(m.Go))
						}
					}
					continue
				}

				// Check pkg.Func(...) calls
				if fm := funcCallRe.FindStringSubmatch(m.Go); fm != nil {
					fnName, argStr := fm[1], fm[2]
					sym, ok := pkgSyms[fnName]
					if !ok {
						report("%s: func %s not in pkgSyms", where, fnName)
						continue
					}
					ft := reflect.TypeOf(sym)
					hasThreadParam := ft.NumIn() > 0 && ft.In(0) == threadType
					if hasThreadParam != m.Thread {
						report("%s: %s has thread=%v, Go first param isThread=%v", where, fnName, m.Thread, hasThreadParam)
					}
					if strings.Contains(argStr, "$th") != m.Thread {
						report("%s: %s $th usage disagrees with thread=%v", where, m.Go, m.Thread)
					}
					wantGoParams := len(jparams)
					if m.Thread {
						wantGoParams++
					}
					if ft.NumIn() != wantGoParams {
						report("%s: %s takes %d Go params, JVM has %d (+thread=%v -> want %d)", where, fnName, ft.NumIn(), len(jparams), m.Thread, wantGoParams)
					}
					if !isCtor {
						if jret == "V" && ft.NumOut() != 0 {
							report("%s: JVM returns void, Go func %s returns %d values", where, fnName, ft.NumOut())
						}
						if jret != "V" && ft.NumOut() == 0 {
							report("%s: JVM returns %s, Go func %s returns void", where, jret, fnName)
						}
					}
					continue
				}

				// Check $recv($th, $args) (SAM callback interfaces)
				if strings.HasPrefix(m.Go, "$recv(") {
					if strings.Contains(m.Go, "$th") != m.Thread {
						report("%s: SAM %q $th disagrees with thread=%v", where, m.Go, m.Thread)
					}
					continue
				}

				// Anything else (e.g. ExecuteWithoutResult wrapper)
				t.Logf("[NOTE] custom template %s => %q (thread=%v)", where, m.Go, m.Thread)
			}
		}
	}
	t.Logf("Total model audit issues found: %d", issues)
	_ = dao.New[dao.DataAccessException]
}

func methNameIf(s string) string { return s }
