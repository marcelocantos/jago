// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pilot;

import java.sql.ResultSet;
import java.sql.SQLException;

import org.springframework.data.jdbc.core.OneToManyResultSetExtractor;

/**
 * An application class that extends OneToManyResultSetExtractor and is
 * passed where a ResultSetExtractor is wanted, as the pilot's class of
 * this name is.
 */
public class JdbcPetVisitExtractor extends OneToManyResultSetExtractor<JdbcPet, Visit, Integer> {
    public JdbcPetVisitExtractor() {
        super(new JdbcPetRowMapper(), new JdbcVisitRowMapper());
    }

    @Override
    protected Integer mapPrimaryKey(ResultSet rs) throws SQLException {
        return rs.getInt("pets_id");
    }

    @Override
    protected Integer mapForeignKey(ResultSet rs) throws SQLException {
        if (rs.getObject("visits_pet_id") == null) {
            return null;
        } else {
            return rs.getInt("visits_pet_id");
        }
    }

    @Override
    protected void addChild(JdbcPet root, Visit child) {
        root.addVisit(child);
    }
}
