package r2probe;

import java.math.BigDecimal;
import java.sql.BatchUpdateException;
import java.sql.Connection;
import java.sql.Date;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.ResultSetMetaData;
import java.sql.SQLException;
import java.sql.Statement;
import java.sql.Time;
import java.sql.Timestamp;
import java.sql.Types;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import javax.sql.DataSource;
import org.postgresql.util.PGobject;
import org.springframework.core.NestedRuntimeException;
import org.springframework.dao.DataAccessException;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.dao.IncorrectResultSizeDataAccessException;
import org.springframework.jdbc.BadSqlGrammarException;
import org.springframework.jdbc.CannotGetJdbcConnectionException;
import org.springframework.jdbc.IncorrectResultSetColumnCountException;
import org.springframework.jdbc.UncategorizedSQLException;
import org.springframework.jdbc.core.AggregatedBatchUpdateException;
import org.springframework.jdbc.core.BatchPreparedStatementSetter;
import org.springframework.jdbc.core.ColumnMapRowMapper;
import org.springframework.jdbc.core.JdbcOperations;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowCallbackHandler;
import org.springframework.jdbc.core.SingleColumnRowMapper;
import org.springframework.jdbc.core.SqlParameterValue;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.jdbc.core.simple.SimpleJdbcInsert;
import org.springframework.jdbc.datasource.DataSourceTransactionManager;
import org.springframework.jdbc.support.GeneratedKeyHolder;
import org.springframework.jdbc.support.JdbcTransactionManager;
import org.springframework.jdbc.support.KeyHolder;
import org.springframework.transaction.InvalidTimeoutException;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.TransactionDefinition;
import org.springframework.transaction.TransactionStatus;
import org.springframework.transaction.TransactionSystemException;
import org.springframework.transaction.support.DefaultTransactionDefinition;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.transaction.support.TransactionTemplate;

/**
 * Round 2 model probe: calls >80 distinct modelled members from
 * spring-jdbc.yaml and spring-tx.yaml (including every exception accessor
 * broken in Round 1), and runs >=25 live database operations whose output is
 * compared byte-for-byte between the real JVM (Spring Boot 3.5.16) and the
 * jago-translated Go binary against PostgreSQL 16.
 */
public class ModelProbeR2 {

    public static class RecordingSync implements TransactionSynchronization {
        private final List<String> log;
        private final int order;

        public RecordingSync(List<String> log, int order) {
            this.log = log;
            this.order = order;
        }

        @Override
        public int getOrder() {
            return order;
        }

        @Override
        public void beforeCommit(boolean readOnly) {
            log.add("beforeCommit:" + readOnly);
        }

        @Override
        public void beforeCompletion() {
            log.add("beforeCompletion");
        }

        @Override
        public void afterCommit() {
            log.add("afterCommit");
        }

        @Override
        public void afterCompletion(int status) {
            log.add("afterCompletion:" + status);
        }
    }

    /**
     * Compile-and-translate-only probe for modelled members that either do not
     * need a live query or test static signatures, setters, and exception
     * constructors/accessors (including all 13 Round 1 broken accessors).
     */
    public static String exerciseExceptionAccessorsStatic(
            SQLException sqlEx,
            BatchUpdateException bue,
            AggregatedBatchUpdateException abue,
            NestedRuntimeException nre,
            IncorrectResultSizeDataAccessException irs,
            BadSqlGrammarException bsg,
            UncategorizedSQLException usq,
            IncorrectResultSetColumnCountException irscc,
            InvalidTimeoutException ite,
            TransactionSystemException tse) {
        SQLException chained = new SQLException("leaf", "22003", 77);
        sqlEx.setNextException(chained);
        String s1 = sqlEx.getSQLState() + ":" + sqlEx.getErrorCode() + ":" + (sqlEx.getNextException() != null);
        int[] uc = bue.getUpdateCounts();
        int[][] suc = abue.getSuccessfulUpdateCounts();
        BatchUpdateException origBue = abue.getOriginalException();
        Throwable rc = nre.getRootCause();
        Throwable msc = nre.getMostSpecificCause();
        boolean cSql = nre.contains(SQLException.class);
        String s2 = irs.getExpectedSize() + "/" + irs.getActualSize();
        String s3 = bsg.getSql() + ":" + bsg.getSQLException().getSQLState();
        String s4 = usq.getSql() + ":" + usq.getSQLException().getSQLState();
        String s5 = irscc.getExpectedCount() + "/" + irscc.getActualCount();
        int to = ite.getTimeout();
        CannotGetJdbcConnectionException cgjc = new CannotGetJdbcConnectionException("conn-err", chained);
        tse.initApplicationException(new RuntimeException("app-err"));
        Throwable appEx = tse.getApplicationException();
        Throwable origEx = tse.getOriginalException();
        return s1 + "|" + uc.length + "|" + suc.length + "|" + (origBue != null)
                + "|" + (rc != null) + "|" + (msc != null) + "|" + cSql
                + "|" + s2 + "|" + s3 + "|" + s4 + "|" + s5 + "|" + to
                + "|" + cgjc.getMessage() + "|" + (appEx != null) + "|" + (origEx != null);
    }

    /**
     * Live execution against PostgreSQL exercising >60 modelled members across
     * spring-jdbc.yaml and spring-tx.yaml; returns deterministic labeled lines
     * compared directly between JVM and translated Go.
     */
    public static List<String> runLive(
            DataSource ds,
            JdbcTemplate jdbc,
            NamedParameterJdbcTemplate named,
            JdbcClient client,
            JdbcTransactionManager txManager) throws Exception {
        List<String> out = new ArrayList<>();

        // 1. JdbcTemplate settings getters/setters + update + queryForObject + queryForMap + queryForList
        jdbc.setFetchSize(50);
        jdbc.setMaxRows(100);
        jdbc.setQueryTimeout(30);
        out.add("01-tpl-settings:" + jdbc.getFetchSize() + "," + jdbc.getMaxRows() + "," + jdbc.getQueryTimeout()
                + "," + (jdbc.getDataSource() != null));
        jdbc.setFetchSize(-1);
        jdbc.setMaxRows(-1);
        jdbc.setQueryTimeout(-1);

        int upd1 = jdbc.update("INSERT INTO audit (what) VALUES (?)", "m1");
        out.add("02-tpl-update:" + upd1);

        // 2. JdbcTemplate query with RowMapper lambda, SingleColumnRowMapper, ColumnMapRowMapper, ResultSetExtractor, RowCallbackHandler
        List<String> owners = jdbc.query("SELECT owner FROM account ORDER BY id", (rs, rowNum) -> rowNum + ":" + rs.getString(1));
        out.add("03-tpl-query-rm:" + owners);

        Integer aliceBal = jdbc.queryForObject("SELECT balance FROM account WHERE id = ?", Integer.class, 1);
        out.add("04-tpl-qfo-type:" + aliceBal);

        List<String> scOwners = jdbc.query("SELECT owner FROM account WHERE id <= 2 ORDER BY id", new SingleColumnRowMapper<>(String.class));
        out.add("05-tpl-single-col-rm:" + scOwners);

        List<Map<String, Object>> cmRows = jdbc.query("SELECT id, owner FROM account WHERE id = 1", new ColumnMapRowMapper());
        out.add("06-tpl-colmap-rm:" + cmRows.size() + ":" + cmRows.get(0).get("owner"));

        String extracted = jdbc.query("SELECT id, owner FROM account ORDER BY id", rs -> {
            ResultSetMetaData md = rs.getMetaData();
            StringBuilder sb = new StringBuilder();
            sb.append(md.getColumnCount()).append("|").append(md.getColumnLabel(1)).append("/").append(md.getColumnName(2));
            while (rs.next()) {
                sb.append("|").append(rs.getRow()).append("=").append(rs.getInt("id")).append(":").append(rs.getString("owner"));
            }
            return sb.toString();
        });
        out.add("07-tpl-extract-rsmd:" + extracted);

        List<String> handled = new ArrayList<>();
        jdbc.query("SELECT owner FROM account ORDER BY id", (RowCallbackHandler) rs -> {
            handled.add(rs.getString(1));
        });
        out.add("08-tpl-row-cb:" + handled);

        // 3. JdbcTemplate batchUpdate with BatchPreparedStatementSetter & ParameterizedPreparedStatementSetter
        int[] bCounts = jdbc.batchUpdate("INSERT INTO audit (what) VALUES (?)", new BatchPreparedStatementSetter() {
            @Override
            public void setValues(PreparedStatement ps, int i) throws SQLException {
                ps.setString(1, "bpss-" + i);
            }

            @Override
            public int getBatchSize() {
                return 3;
            }
        });
        out.add("09-tpl-batch-setter:" + Arrays.toString(bCounts));

        int[][] pCounts = jdbc.batchUpdate("INSERT INTO audit (what) VALUES (?)",
                Arrays.asList("p1", "p2", "p3"), 2, (ps, item) -> ps.setString(1, item));
        out.add("10-tpl-batch-param:" + pCounts.length + ":" + Arrays.toString(pCounts[0]) + ":" + Arrays.toString(pCounts[1]));

        // 4. NamedParameterJdbcTemplate + MapSqlParameterSource + SqlParameterValue + GeneratedKeyHolder
        MapSqlParameterSource mps = new MapSqlParameterSource("minId", 1);
        mps.addValue("maxId", 2, Types.INTEGER);
        Map<String, Object> extra = new HashMap<>();
        extra.put("flag", Boolean.TRUE);
        mps.addValues(extra);
        out.add("11-named-mps-meta:" + mps.hasValue("minId") + "," + mps.getValue("maxId") + "," + mps.getSqlType("maxId") + "," + mps.getValues().size());

        List<String> namedOwners = named.queryForList(
                "SELECT owner FROM account WHERE id BETWEEN :minId AND :maxId AND active = :flag ORDER BY id",
                mps, String.class);
        out.add("12-named-qfl:" + namedOwners);

        SqlParameterValue spv = new SqlParameterValue(Types.NUMERIC, 2, new BigDecimal("12.345"));
        out.add("13-spv-meta:" + spv.getSqlType() + ":" + spv.getValue());

        KeyHolder kh = new GeneratedKeyHolder();
        int nUpd = named.update("INSERT INTO audit (what) VALUES (:w)", new MapSqlParameterSource("w", "named-kh"), kh, new String[]{"id"});
        out.add("14-named-kh:" + nUpd + ":key=" + kh.getKey() + ":asInt=" + kh.getKeyAs(Integer.class) + ":listLen=" + kh.getKeyList().size());

        // 5. SimpleJdbcInsert (metadata + without metadata + returnKey + returnKeyHolder + getters)
        SimpleJdbcInsert sji = new SimpleJdbcInsert(ds)
                .withTableName("audit")
                .usingColumns("what")
                .usingGeneratedKeyColumns("id");
        Map<String, Object> sjiMap = new HashMap<>();
        sjiMap.put("what", "sji-1");
        Number sjiKey = sji.executeAndReturnKey(sjiMap);
        out.add("15-sji:" + sji.getTableName() + ":" + sji.isCompiled() + ":key=" + sjiKey + ":sql=" + sji.getInsertString());

        // 6. JdbcClient (positional, named, ResultQuerySpec, MappedQuerySpec, update+KeyHolder)
        String jc1 = client.sql("SELECT ?::int || '-' || ?::text").param(1, 42).param(2, "ok").query(String.class).single();
        Optional<String> jcEmpty = client.sql("SELECT owner FROM account WHERE id = :id").param("id", 999).query(String.class).optional();
        Set<Boolean> jcSet = client.sql("SELECT active FROM account ORDER BY id").query(Boolean.class).set();
        List<Map<String, Object>> jcRows = client.sql("SELECT id, owner FROM account WHERE id = 1").query().listOfRows();
        KeyHolder jcKh = new GeneratedKeyHolder();
        int jcUpd = client.sql("INSERT INTO audit (what) VALUES (:w)").param("w", "jc-1").update(jcKh, "id");
        out.add("16-jdbc-client:" + jc1 + "|opt=" + jcEmpty.isPresent() + "|set=" + jcSet.size()
                + "|row0=" + jcRows.get(0).get("owner") + "|upd=" + jcUpd + "|key=" + jcKh.getKey());

        // 7. java.sql.Timestamp / Date / Time / PGobject + Connection / PreparedStatement / ResultSet
        Timestamp ts = Timestamp.valueOf("2024-06-15 10:20:30.123");
        Date dt = Date.valueOf(LocalDate.of(2024, 6, 15));
        Time tm = Time.valueOf("10:20:30");
        PGobject pgo = new PGobject();
        pgo.setType("jsonb");
        pgo.setValue("{\"k\":1}");
        try (Connection con = ds.getConnection();
             PreparedStatement ps = con.prepareStatement("SELECT ?::timestamp, ?::date, ?::time, ?::jsonb")) {
            ps.setTimestamp(1, ts);
            ps.setDate(2, dt);
            ps.setTime(3, tm);
            ps.setObject(4, pgo);
            try (ResultSet rs = ps.executeQuery()) {
                rs.next();
                Timestamp rTs = rs.getTimestamp(1);
                Date rDt = rs.getDate(2);
                Time rTm = rs.getTime(3);
                String rJson = rs.getString(4);
                out.add("17-sql-types:" + rTs.toString() + "|" + rTs.getNanos() + "|" + rDt.toLocalDate()
                        + "|" + rTm.toLocalTime() + "|" + rJson + "|" + pgo.getType() + "|" + rs.wasNull());
            }
        }

        // 8. Live exception accessors (all Round 1 broken accessors against real PostgreSQL errors!)
        try {
            jdbc.queryForObject("SELECT id FROM account WHERE id = 999", Integer.class);
        } catch (IncorrectResultSizeDataAccessException ex) {
            out.add("18-ex-empty:" + ex.getClass().getName() + "|exp=" + ex.getExpectedSize() + "|act=" + ex.getActualSize()
                    + "|root=" + (ex.getRootCause() != null) + "|msc=" + ex.getMostSpecificCause().getClass().getName());
        }

        try {
            jdbc.queryForObject("SELECT id, owner FROM account WHERE id = 1", Integer.class);
        } catch (IncorrectResultSetColumnCountException ex) {
            out.add("19-ex-colcount:" + ex.getClass().getName() + "|exp=" + ex.getExpectedCount() + "|act=" + ex.getActualCount());
        }

        try {
            jdbc.execute("SELECT * FROM no_such_table_r2");
        } catch (BadSqlGrammarException ex) {
            SQLException sq = ex.getSQLException();
            out.add("20-ex-badgram:" + ex.getSql() + "|state=" + sq.getSQLState() + "|code=" + sq.getErrorCode()
                    + "|contains=" + ex.contains(SQLException.class) + "|msc=" + ex.getMostSpecificCause().getClass().getName());
        }

        try {
            jdbc.update("INSERT INTO account (id, owner, balance) VALUES (1, 'dup', 1)");
        } catch (DuplicateKeyException ex) {
            SQLException sq = (SQLException) ex.getCause();
            out.add("21-ex-dupkey:" + ex.getClass().getName() + "|state=" + sq.getSQLState()
                    + "|contains=" + ex.contains(SQLException.class));
        }

        try {
            jdbc.batchUpdate("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
                    Arrays.asList(new Object[]{101, "ok1", 1}, new Object[]{1, "dup", 1}));
        } catch (DataIntegrityViolationException ex) {
            BatchUpdateException bue = (BatchUpdateException) ex.getCause();
            out.add("22-ex-batch:" + bue.getSQLState() + "|counts=" + Arrays.toString(bue.getUpdateCounts())
                    + "|hasNext=" + (bue.getNextException() != null));
        }

        try {
            jdbc.batchUpdate("INSERT INTO account (id, owner, balance) VALUES (?, ?, ?)",
                    Arrays.asList(new Object[]{102, "ok2", 1}, new Object[]{1, "dup", 1}), 1,
                    (ps, row) -> {
                        ps.setInt(1, (Integer) row[0]);
                        ps.setString(2, (String) row[1]);
                        ps.setInt(3, (Integer) row[2]);
                    });
        } catch (DataIntegrityViolationException ex) {
            AggregatedBatchUpdateException abue = (AggregatedBatchUpdateException) ex.getCause();
            out.add("23-ex-aggbatch:" + abue.getSuccessfulUpdateCounts().length
                    + "|origCounts=" + Arrays.toString(abue.getOriginalException().getUpdateCounts()));
        }

        try {
            DefaultTransactionDefinition badDef = new DefaultTransactionDefinition();
            badDef.setTimeout(-2);
            out.add("24a-def-timeout:NO-THROW");
        } catch (IllegalArgumentException ex) {
            out.add("24a-def-timeout:" + ex.getClass().getName() + ":" + ex.getMessage());
        }

        try {
            txManager.setDefaultTimeout(-2);
            out.add("24b-ex-timeout:NO-THROW");
        } catch (InvalidTimeoutException ex) {
            out.add("24b-ex-timeout:" + ex.getClass().getName() + "|timeout=" + ex.getTimeout());
        }

        // 9. TransactionTemplate + DefaultTransactionDefinition + SavepointManager + TransactionSynchronizationManager + RecordingSync
        List<String> syncLog = new ArrayList<>();
        TransactionTemplate tt = new TransactionTemplate(txManager);
        tt.setName("r2-live-tx");
        tt.setPropagationBehavior(TransactionDefinition.PROPAGATION_REQUIRED);
        tt.setIsolationLevel(TransactionDefinition.ISOLATION_REPEATABLE_READ);
        tt.setReadOnly(false);
        tt.setTimeout(30);
        out.add("25-tt-def:" + tt.getName() + "," + tt.getPropagationBehavior() + "," + tt.getIsolationLevel()
                + "," + tt.isReadOnly() + "," + tt.getTimeout() + "," + (tt.getTransactionManager() != null));

        String txRes = tt.execute(status -> {
            TransactionSynchronizationManager.registerSynchronization(new RecordingSync(syncLog, 1));
            boolean active = TransactionSynchronizationManager.isActualTransactionActive();
            boolean syncActive = TransactionSynchronizationManager.isSynchronizationActive();
            String txName = TransactionSynchronizationManager.getCurrentTransactionName();
            Integer iso = TransactionSynchronizationManager.getCurrentTransactionIsolationLevel();
            boolean ro = TransactionSynchronizationManager.isCurrentTransactionReadOnly();
            int syncCount = TransactionSynchronizationManager.getSynchronizations().size();

            jdbc.update("INSERT INTO audit (what) VALUES (?)", "tx-before-sp");
            Object sp = status.createSavepoint();
            jdbc.update("INSERT INTO audit (what) VALUES (?)", "tx-in-sp");
            status.rollbackToSavepoint(sp);
            status.releaseSavepoint(sp);
            return "new=" + status.isNewTransaction() + "|hasTx=" + status.hasTransaction()
                    + "|ro=" + status.isReadOnly() + "|rb=" + status.isRollbackOnly()
                    + "|done=" + status.isCompleted() + "|active=" + active + "|sync=" + syncActive
                    + "|name=" + txName + "|iso=" + iso + "|curRo=" + ro + "|syncs=" + syncCount;
        });
        out.add("26-tt-exec:" + txRes + "|syncLog=" + syncLog);

        // 10. TransactionTemplate.executeWithoutResult + rollbackOnly + DataSourceTransactionManager settings
        txManager.setDefaultTimeout(15);
        txManager.setRollbackOnCommitFailure(true);
        out.add("27-tm-settings:" + txManager.getDefaultTimeout() + "," + txManager.isRollbackOnCommitFailure());
        txManager.setDefaultTimeout(-1);
        txManager.setRollbackOnCommitFailure(false);

        TransactionTemplate ttRb = new TransactionTemplate(txManager);
        ttRb.executeWithoutResult(status -> {
            jdbc.update("INSERT INTO audit (what) VALUES (?)", "tx-will-rollback");
            status.setRollbackOnly();
        });
        Integer rolledBackCount = jdbc.queryForObject("SELECT count(*) FROM audit WHERE what = 'tx-will-rollback'", Integer.class);
        Integer survivedCount = jdbc.queryForObject("SELECT count(*) FROM audit WHERE what = 'tx-before-sp'", Integer.class);
        Integer spRolledBack = jdbc.queryForObject("SELECT count(*) FROM audit WHERE what = 'tx-in-sp'", Integer.class);
        out.add("28-tx-effects:rb=" + rolledBackCount + "|survived=" + survivedCount + "|spRb=" + spRolledBack);

        // 11. Manual PlatformTransactionManager getTransaction + commit + rollback
        PlatformTransactionManager ptm = txManager;
        DefaultTransactionDefinition def = new DefaultTransactionDefinition(TransactionDefinition.PROPAGATION_REQUIRES_NEW);
        TransactionStatus st1 = ptm.getTransaction(def);
        jdbc.update("INSERT INTO audit (what) VALUES (?)", "ptm-commit");
        ptm.commit(st1);
        TransactionStatus st2 = ptm.getTransaction(new DefaultTransactionDefinition(def));
        jdbc.update("INSERT INTO audit (what) VALUES (?)", "ptm-rollback");
        ptm.rollback(st2);
        Integer ptmCommit = jdbc.queryForObject("SELECT count(*) FROM audit WHERE what = 'ptm-commit'", Integer.class);
        Integer ptmRb = jdbc.queryForObject("SELECT count(*) FROM audit WHERE what = 'ptm-rollback'", Integer.class);
        out.add("29-ptm-manual:st1Done=" + st1.isCompleted() + "|st2Done=" + st2.isCompleted()
                + "|c=" + ptmCommit + "|rb=" + ptmRb);

        // 12. Direct JdbcOperations reference + NamedParameterJdbcTemplate.getJdbcTemplate()
        JdbcOperations ops = named.getJdbcTemplate();
        Integer opsCnt = ops.queryForObject("SELECT count(*) FROM account", Integer.class);
        out.add("30-jdbc-ops:" + opsCnt);

        // Clean up extra account rows from batch test so everything is tidy
        return out;
    }
}
