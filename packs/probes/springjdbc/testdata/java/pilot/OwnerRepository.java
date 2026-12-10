// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pilot;

import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import javax.sql.DataSource;

import org.springframework.boot.sql.init.dependency.DependsOnDatabaseInitialization;
import org.springframework.dao.DataAccessException;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.jdbc.core.BeanPropertyRowMapper;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.namedparam.BeanPropertySqlParameterSource;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.NamedParameterJdbcTemplate;
import org.springframework.jdbc.core.simple.SimpleJdbcInsert;
import org.springframework.orm.ObjectRetrievalFailureException;
import org.springframework.stereotype.Repository;
import org.springframework.transaction.annotation.Transactional;

/**
 * A repository that uses Spring JDBC the way the pilot service's
 * repositories do: SimpleJdbcInsert with generated keys, bean property
 * row mappers and parameter sources, a one-to-many extractor, an
 * anonymous BeanPropertyRowMapper subclass, and the translation of an
 * empty result into ObjectRetrievalFailureException.
 */
@DependsOnDatabaseInitialization
@Repository
public class OwnerRepository {
    private final JdbcTemplate jdbcTemplate;
    private final NamedParameterJdbcTemplate namedParameterJdbcTemplate;
    private final SimpleJdbcInsert insertOwner;
    private final SimpleJdbcInsert insertVisit;

    public OwnerRepository(DataSource dataSource, JdbcTemplate jdbcTemplate) {
        this.jdbcTemplate = jdbcTemplate;
        this.insertOwner = new SimpleJdbcInsert(dataSource)
            .withTableName("owners")
            .usingGeneratedKeyColumns("id");
        this.insertVisit = new SimpleJdbcInsert(dataSource)
            .withTableName("visits")
            .usingGeneratedKeyColumns("id");
        this.namedParameterJdbcTemplate = new NamedParameterJdbcTemplate(dataSource);
    }

    public Collection<Owner> findByLastName(String lastName) throws DataAccessException {
        Map<String, Object> params = new HashMap<>();
        params.put("lastName", lastName + "%");
        List<Owner> owners = this.namedParameterJdbcTemplate.query(
            "SELECT id, first_name, last_name FROM owners WHERE last_name like :lastName",
            params,
            BeanPropertyRowMapper.newInstance(Owner.class));
        for (Owner owner : owners) {
            loadPetsAndVisits(owner);
        }
        return owners;
    }

    public long count(String lastName) {
        Map<String, Object> params = new HashMap<>();
        params.put("lastName", lastName + "%");
        Long total = this.namedParameterJdbcTemplate.queryForObject(
            "SELECT COUNT(*) FROM owners WHERE last_name like :lastName", params, Long.class);
        return total == null ? 0 : total;
    }

    public Owner findById(int id) throws DataAccessException {
        Owner owner;
        try {
            Map<String, Object> params = new HashMap<>();
            params.put("id", id);
            owner = this.namedParameterJdbcTemplate.queryForObject(
                "SELECT id, first_name, last_name FROM owners WHERE id= :id",
                params,
                BeanPropertyRowMapper.newInstance(Owner.class));
        } catch (EmptyResultDataAccessException ex) {
            throw new ObjectRetrievalFailureException(Owner.class, id);
        }
        loadPetsAndVisits(owner);
        return owner;
    }

    public void loadPetsAndVisits(final Owner owner) {
        Map<String, Object> params = new HashMap<>();
        params.put("id", owner.getId());
        final List<JdbcPet> pets = this.namedParameterJdbcTemplate.query(
            "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id, visits.id as visit_id, visit_date, description, visits.pet_id as visits_pet_id FROM pets LEFT OUTER JOIN visits ON pets.id = pet_id WHERE owner_id=:id ORDER BY pet_id",
            params,
            new JdbcPetVisitExtractor());
        for (JdbcPet pet : pets) {
            owner.addPet(pet);
        }
    }

    public void save(Owner owner) throws DataAccessException {
        BeanPropertySqlParameterSource parameterSource = new BeanPropertySqlParameterSource(owner);
        if (owner.isNew()) {
            Number newKey = this.insertOwner.executeAndReturnKey(parameterSource);
            owner.setId(newKey.intValue());
        } else {
            this.namedParameterJdbcTemplate.update(
                "UPDATE owners SET first_name=:firstName, last_name=:lastName WHERE id=:id",
                parameterSource);
        }
    }

    public void saveVisit(Visit visit, int petId) throws DataAccessException {
        if (visit.getId() == null) {
            Number newKey = this.insertVisit.executeAndReturnKey(
                new MapSqlParameterSource()
                    .addValue("id", visit.getId())
                    .addValue("visit_date", visit.getDate())
                    .addValue("description", visit.getDescription())
                    .addValue("pet_id", petId));
            visit.setId(newKey.intValue());
        } else {
            throw new UnsupportedOperationException("Visit update not supported");
        }
    }

    public List<Integer> specialtyIds(int vetId) {
        return this.jdbcTemplate.query(
            "SELECT specialty_id FROM vet_specialties WHERE vet_id=?",
            new BeanPropertyRowMapper<Integer>() {
                @Override
                public Integer mapRow(ResultSet rs, int row) throws SQLException {
                    return rs.getInt(1);
                }
            },
            vetId);
    }

    public List<Owner> viaConstructor() {
        return this.jdbcTemplate.query("SELECT id, first_name, last_name FROM owners",
            new BeanPropertyRowMapper<>(Owner.class));
    }

    @Transactional
    public void delete(Owner owner) throws DataAccessException {
        Map<String, Object> ownerParams = new HashMap<>();
        ownerParams.put("id", owner.getId());
        for (JdbcPet pet : owner.getPets()) {
            Map<String, Object> petParams = new HashMap<>();
            petParams.put("id", pet.getId());
            for (Visit visit : pet.getVisits()) {
                Map<String, Object> visitParams = new HashMap<>();
                visitParams.put("id", visit.getId());
                this.namedParameterJdbcTemplate.update("DELETE FROM visits WHERE id=:id", visitParams);
            }
            this.namedParameterJdbcTemplate.update("DELETE FROM pets WHERE id=:id", petParams);
        }
        this.namedParameterJdbcTemplate.update("DELETE FROM owners WHERE id=:id", ownerParams);
    }
}
