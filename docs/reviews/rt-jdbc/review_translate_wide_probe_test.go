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

func TestReviewJdbcTxTranslateWide(t *testing.T) {
	work := t.TempDir()
	src := filepath.Join(work, "src", "review")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	javaSrc := `package review;

import java.math.BigDecimal;
import java.sql.Types;
import java.util.List;
import java.util.Map;
import javax.sql.DataSource;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.SqlParameterValue;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.jdbc.support.GeneratedKeyHolder;
import org.springframework.jdbc.support.KeyHolder;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.TransactionStatus;
import org.springframework.transaction.support.DefaultTransactionDefinition;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.transaction.support.TransactionTemplate;

public class WideProbe {
    public String runAll(DataSource ds, JdbcTemplate jt, NamedParameterJdbcTemplate nt, JdbcClient jc, PlatformTransactionManager tm, TransactionTemplate tt) {
        KeyHolder kh = new GeneratedKeyHolder();
        MapSqlParameterSource p = new MapSqlParameterSource("a", 1).addValue("b", new BigDecimal("1.23"), Types.NUMERIC);
        nt.update("INSERT INTO t VALUES (:a, :b)", p, kh, new String[]{"id"});
        List<String> rows = jt.query("SELECT x FROM t WHERE a = ?", (rs, rowNum) -> rs.getString(1), 1);
        List<Map<String, Object>> maps = nt.queryForList("SELECT * FROM t WHERE a = :a", Map.of("a", 1));
        int cnt = jc.sql("SELECT count(*) FROM t WHERE a = :a").param("a", new SqlParameterValue(Types.INTEGER, 1)).query(Integer.class).single();
        DefaultTransactionDefinition def = new DefaultTransactionDefinition(TransactionDefinition.PROPAGATION_REQUIRES_NEW);
        def.setIsolationLevel(TransactionDefinition.ISOLATION_SERIALIZABLE);
        def.setReadOnly(true);
        def.setTimeout(5);
        TransactionStatus st = tm.getTransaction(def);
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override
            public void afterCommit() {
                jt.update("SELECT 1");
            }
        });
        st.setRollbackOnly();
        tm.commit(st);
        tt.executeWithoutResult(s -> s.setRollbackOnly());
        return rows.size() + ":" + maps.size() + ":" + cnt + ":" + kh.getKey();
    }
}
`
	if err := os.WriteFile(filepath.Join(src, "WideProbe.java"), []byte(javaSrc), 0o644); err != nil {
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
	var classes []string
	for _, n := range m.Names {
		if strings.HasPrefix(n, "review/") && m.Classes[n].Tree != nil {
			classes = append(classes, n)
		}
	}
	res, err := Translate(&Args{
		Model:   m,
		Packs:   pm,
		Module:  "github.com/marcelocantos/jago",
		Classes: classes,
	})
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	t.Logf("DIAGNOSTICS (%d):", len(res.Diagnostics))
	for _, d := range res.Diagnostics {
		t.Logf("  %s: %s", d.Kind, d.Message)
	}
	repoRoot, _ := filepath.Abs(filepath.Join("..", ".."))
	genDir := filepath.Join(repoRoot, "tmpprobe2")
	_ = os.RemoveAll(genDir)
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(genDir)
	for name, srcBytes := range res.Files {
		_ = os.WriteFile(filepath.Join(genDir, name), srcBytes, 0o644)
	}

	cmd := exec.Command("go", "build", "./tmpprobe2")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "GOWORK=off")
	bOut, bErr := cmd.CombinedOutput()
	t.Logf("GO BUILD OUTPUT:\n%s", string(bOut))
	if bErr != nil {
		t.Fatalf("go build failed: %v", bErr)
	}
}
