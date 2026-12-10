package translate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
	"github.com/marcelocantos/jago/packs"
)

func TestReviewJdbcTxTranslate(t *testing.T) {
	work := t.TempDir()
	src := filepath.Join(work, "src", "review")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	javaSrc := `package review;

import java.sql.SQLException;
import org.springframework.dao.DataAccessException;
import org.springframework.dao.IncorrectResultSizeDataAccessException;
import org.springframework.jdbc.BadSqlGrammarException;
import org.springframework.jdbc.CannotGetJdbcConnectionException;
import org.springframework.jdbc.UncategorizedSQLException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.transaction.TransactionSystemException;
import org.springframework.transaction.support.TransactionTemplate;

public class Probe {
    public String sqlEx(SQLException e) {
        return e.getSQLState() + ":" + e.getErrorCode() + ":" + e.getNextException();
    }
    public String daoEx(DataAccessException e) {
        return "" + e.getRootCause() + ":" + e.getMostSpecificCause();
    }
    public String sizeEx(IncorrectResultSizeDataAccessException e) {
        return e.getExpectedSize() + ":" + e.getActualSize();
    }
    public String grammarEx(BadSqlGrammarException e) {
        return e.getSql() + ":" + e.getSQLException();
    }
    public String uncatEx(UncategorizedSQLException e) {
        return e.getSql() + ":" + e.getSQLException();
    }
    public String txSysEx(TransactionSystemException e) {
        return "" + e.getApplicationException() + ":" + e.getOriginalException();
    }
    public RuntimeException newConnEx(SQLException e) {
        return new CannotGetJdbcConnectionException("boom", e);
    }
    public int basicOps(JdbcTemplate jt, NamedParameterJdbcTemplate nt, JdbcClient jc, TransactionTemplate tt) {
        Integer n = tt.execute(st -> {
            int a = jt.queryForObject("SELECT 1", Integer.class);
            int b = jc.sql("SELECT 1").query(Integer.class).single();
            return a + b;
        });
        return n == null ? 0 : n;
    }
}
`
	if err := os.WriteFile(filepath.Join(src, "Probe.java"), []byte(javaSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	var cp []string
	gradleCache := "/Volumes/Storage/worktrees/jago-review-jdbc-rerecord/gradle-home/caches/modules-2/files-2.1"
	_ = filepath.WalkDir(gradleCache, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".jar") && !strings.HasSuffix(p, "-sources.jar") && !strings.HasSuffix(p, "-javadoc.jar") {
			cp = append(cp, p)
		}
		return nil
	})
	out := filepath.Join(work, "trees")
	sum, err := frontend.Export(&frontend.Args{
		SourceRoots: []string{filepath.Join(work, "src")},
		Classpath:   cp,
		OutDir:      out,
		WorkDir:     filepath.Join(work, "javac"),
	})
	if err != nil {
		t.Fatalf("frontend.Export: %v", err)
	}
	if len(sum.Unresolved) > 0 {
		t.Fatalf("unresolved: %v", sum.Unresolved)
	}
	units, err := frontend.Load(out)
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(work, "javac", "classes"), cp)
	if err != nil {
		t.Fatal(err)
	}
	m := model.Build(app, units)
	pm, err := packs.LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	res, err := Translate(&Args{
		Model:   m,
		Packs:   pm,
		Module:  "github.com/marcelocantos/jago",
		Classes: []string{"review/Probe"},
	})
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	t.Logf("DIAGNOSTICS (%d):", len(res.Diagnostics))
	for _, d := range res.Diagnostics {
		t.Logf("  %s: %s", d.Kind, d.Message)
	}
	repoRoot, _ := filepath.Abs(filepath.Join("..", ".."))
	genDir := filepath.Join(repoRoot, "tmpprobe")
	_ = os.RemoveAll(genDir)
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(genDir)
	for name, srcBytes := range res.Files {
		_ = os.WriteFile(filepath.Join(genDir, name), srcBytes, 0o644)
	}

	cmd := exec.Command("go", "build", "./tmpprobe")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOWORK=off")
	bOut, bErr := cmd.CombinedOutput()
	t.Logf("GO BUILD OUTPUT:\n%s", string(bOut))
	if bErr != nil {
		t.Fatalf("go build failed: %v", bErr)
	}
}
