// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pilot;

import java.sql.BatchUpdateException;
import java.sql.SQLException;
import java.util.List;

import org.springframework.dao.DataAccessException;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.dao.DataRetrievalFailureException;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.dao.IncorrectResultSizeDataAccessException;
import org.springframework.jdbc.BadSqlGrammarException;
import org.springframework.jdbc.UncategorizedSQLException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.ResultSetExtractor;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.orm.ObjectRetrievalFailureException;
import org.springframework.transaction.TransactionSystemException;

/**
 * Catch blocks and throws that use the exception accessors, and
 * lambdas for the callback interfaces.
 */
public class Failures {
    /** An application exception that extends a modelled one. */
    public static class OwnerMissing extends DataRetrievalFailureException {
        private final int id;

        public OwnerMissing(int id, Throwable cause) {
            super("owner " + id, cause);
            this.id = id;
        }

        public int id() { return id; }
    }

    public String describe(JdbcTemplate jdbc, String sql) {
        try {
            jdbc.update(sql);
            return "ok";
        } catch (DuplicateKeyException e) {
            return "duplicate: " + e.getMessage() + " / " + e.getMostSpecificCause().getMessage();
        } catch (DataIntegrityViolationException e) {
            Throwable root = e.getRootCause();
            return "integrity: " + e.getMessage() + " / " + (root == null ? "none" : root.getClass().getName())
                + " / " + e.contains(SQLException.class) + " / " + e.getCause();
        } catch (BadSqlGrammarException e) {
            SQLException sqlEx = e.getSQLException();
            return "grammar: " + e.getSql() + " / " + sqlEx.getSQLState() + " / " + sqlEx.getErrorCode()
                + " / " + sqlEx.getNextException();
        } catch (UncategorizedSQLException e) {
            return "uncategorized: " + e.getSql() + " / " + e.getSQLException().getSQLState();
        } catch (IncorrectResultSizeDataAccessException e) {
            return "size: " + e.getExpectedSize() + " / " + e.getActualSize();
        } catch (TransactionSystemException e) {
            return "tx: " + e.getOriginalException() + " / " + e.getApplicationException();
        } catch (DataAccessException e) {
            return "other: " + e.getClass().getName() + " / " + e.getLocalizedMessage() + " / " + e.getRootCause();
        }
    }

    public int[] counts(BatchUpdateException e) {
        return e.getUpdateCounts();
    }

    public Owner find(JdbcTemplate jdbc, int id) {
        RowMapper<Owner> mapper = (rs, row) -> {
            Owner owner = new Owner();
            owner.setId(rs.getInt("id"));
            owner.setLastName(rs.getString("last_name"));
            return owner;
        };
        try {
            return jdbc.queryForObject("SELECT id, last_name FROM owners WHERE id = ?", mapper, id);
        } catch (IncorrectResultSizeDataAccessException e) {
            throw new OwnerMissing(id, e);
        }
    }

    public int total(JdbcTemplate jdbc) {
        ResultSetExtractor<Integer> sum = rs -> {
            int n = 0;
            while (rs.next()) {
                n += rs.getInt(1);
            }
            return n;
        };
        Integer result = jdbc.query("SELECT id FROM owners", sum);
        return result == null ? 0 : result;
    }

    public List<JdbcPet> pets(JdbcTemplate jdbc) {
        return jdbc.query("SELECT pets.id as pets_id, name, birth_date, type_id, owner_id FROM pets", new JdbcPetRowMapper());
    }

    public String missing(Object id) {
        ObjectRetrievalFailureException e = new ObjectRetrievalFailureException(Owner.class, id);
        return e.getPersistentClassName() + " / " + e.getIdentifier() + " / " + e.getMessage()
            + " / " + (e.getPersistentClass() == Owner.class);
    }

    public boolean isMissing(RuntimeException e) {
        return e instanceof OwnerMissing m && m.id() > 0 || e instanceof DataRetrievalFailureException;
    }
}
