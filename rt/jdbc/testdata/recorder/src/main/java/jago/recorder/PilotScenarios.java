// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jago.recorder;

import java.math.BigDecimal;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.springframework.dao.DataAccessException;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.dao.EmptyResultDataAccessException;
import org.springframework.data.jdbc.core.OneToManyResultSetExtractor.ExpectedResults;
import org.springframework.jdbc.core.BeanPropertyRowMapper;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.jdbc.core.namedparam.BeanPropertySqlParameterSource;
import org.springframework.jdbc.core.namedparam.MapSqlParameterSource;
import org.springframework.jdbc.core.namedparam.SqlParameterSource;
import org.springframework.jdbc.core.simple.SimpleJdbcInsert;
import org.springframework.jdbc.support.KeyHolder;
import org.springframework.orm.ObjectRetrievalFailureException;

import jago.recorder.Pets.Gadget;
import jago.recorder.Pets.JdbcPet;
import jago.recorder.Pets.JdbcPetRowMapper;
import jago.recorder.Pets.JdbcPetVisitExtractor;
import jago.recorder.Pets.JdbcVisitRowMapper;
import jago.recorder.Pets.NoDefault;
import jago.recorder.Pets.Owner;
import jago.recorder.Pets.Pet;
import jago.recorder.Pets.PetType;
import jago.recorder.Pets.Visit;
import jago.recorder.RecorderApplication.Scenario;

/**
 * What the pilot service's JDBC repositories use: SimpleJdbcInsert,
 * BeanPropertyRowMapper, BeanPropertySqlParameterSource over entity
 * classes, OneToManyResultSetExtractor, ObjectRetrievalFailureException.
 * The repository methods are the pilot's own, statement for statement.
 */
final class PilotScenarios {

    private PilotScenarios() {
    }

    static final String OWNER_COLUMNS = "SELECT id, first_name, last_name, address, city, telephone FROM owners";
    static final String PETS_AND_VISITS = "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id, "
            + "visits.id as visit_id, visit_date, description, visits.pet_id as visits_pet_id "
            + "FROM pets LEFT OUTER JOIN visits ON pets.id = visits.pet_id WHERE owner_id=:id ORDER BY pets.id";

    static Owner owner(Integer id, String first, String last, String address, String city, String telephone) {
        Owner o = new Owner();
        o.setId(id);
        o.setFirstName(first);
        o.setLastName(last);
        o.setAddress(address);
        o.setCity(city);
        o.setTelephone(telephone);
        return o;
    }

    /** The pilot's JdbcOwnerRepositoryImpl, with its statements. */
    static final class OwnerRepository {
        private final Ctx c;
        private final SimpleJdbcInsert insertOwner;

        OwnerRepository(Ctx c) {
            this.c = c;
            this.insertOwner = new SimpleJdbcInsert(c.dataSource).withTableName("owners").usingGeneratedKeyColumns("id");
        }

        Collection<PetType> getPetTypes() {
            return c.named.query("SELECT id, name FROM types ORDER BY name", new HashMap<String, Object>(),
                    BeanPropertyRowMapper.newInstance(PetType.class));
        }

        void loadPetsAndVisits(Owner owner) {
            Map<String, Object> params = new HashMap<>();
            params.put("id", owner.getId());
            List<JdbcPet> pets = c.named.query(PETS_AND_VISITS, params, new JdbcPetVisitExtractor());
            Collection<PetType> petTypes = getPetTypes();
            for (JdbcPet pet : pets) {
                pet.setType(getById(petTypes, PetType.class, pet.getTypeId()));
                owner.addPet(pet);
            }
        }

        Owner findById(int id) throws DataAccessException {
            Owner owner;
            try {
                Map<String, Object> params = new HashMap<>();
                params.put("id", id);
                owner = c.named.queryForObject(OWNER_COLUMNS + " WHERE id= :id", params,
                        BeanPropertyRowMapper.newInstance(Owner.class));
            } catch (EmptyResultDataAccessException ex) {
                throw new ObjectRetrievalFailureException(Owner.class, id);
            }
            loadPetsAndVisits(owner);
            return owner;
        }

        Collection<Owner> findByLastName(String lastName) {
            Map<String, Object> params = new HashMap<>();
            params.put("lastName", lastName + "%");
            List<Owner> owners = c.named.query(OWNER_COLUMNS + " WHERE last_name like :lastName", params,
                    BeanPropertyRowMapper.newInstance(Owner.class));
            for (Owner owner : owners) {
                loadPetsAndVisits(owner);
            }
            return owners;
        }

        void save(Owner owner) {
            BeanPropertySqlParameterSource parameterSource = new BeanPropertySqlParameterSource(owner);
            if (owner.isNew()) {
                Number newKey = this.insertOwner.executeAndReturnKey(parameterSource);
                owner.setId(newKey.intValue());
            } else {
                c.named.update("UPDATE owners SET first_name=:firstName, last_name=:lastName, address=:address, "
                        + "city=:city, telephone=:telephone WHERE id=:id", parameterSource);
            }
        }
    }

    /** The pilot's EntityUtils.getById. */
    static <T extends Pets.BaseEntity> T getById(Collection<T> entities, Class<T> entityClass, int entityId) {
        for (T entity : entities) {
            if (entity.getId() == entityId && entityClass.isInstance(entity)) {
                return entity;
            }
        }
        throw new ObjectRetrievalFailureException(entityClass, entityId);
    }

    /** The pilot's JdbcVisitRepositoryImpl.save and its parameter source. */
    static final class VisitRepository {
        private final Ctx c;
        private final SimpleJdbcInsert insertVisit;

        VisitRepository(Ctx c) {
            this.c = c;
            this.insertVisit = new SimpleJdbcInsert(c.dataSource).withTableName("visits").usingGeneratedKeyColumns("id");
        }

        MapSqlParameterSource createVisitParameterSource(Visit visit) {
            return new MapSqlParameterSource()
                    .addValue("id", visit.getId())
                    .addValue("visit_date", visit.getDate())
                    .addValue("description", visit.getDescription())
                    .addValue("pet_id", visit.getPet().getId());
        }

        void save(Visit visit) {
            if (visit.isNew()) {
                Number newKey = this.insertVisit.executeAndReturnKey(createVisitParameterSource(visit));
                visit.setId(newKey.intValue());
            } else {
                c.named.update("UPDATE visits SET visit_date=:visit_date, description=:description, pet_id=:pet_id WHERE id=:id ",
                        createVisitParameterSource(visit));
            }
        }

        /** The pilot's JdbcVisitRowMapperExt. */
        final class JdbcVisitRowMapperExt implements RowMapper<Visit> {
            @Override
            public Visit mapRow(ResultSet rs, int rowNum) throws SQLException {
                Visit visit = new Visit();
                visit.setId(rs.getInt("visit_id"));
                java.util.Date visitDate = rs.getDate("visit_date");
                visit.setDate(new java.sql.Date(visitDate.getTime()).toLocalDate());
                visit.setDescription(rs.getString("description"));
                Map<String, Object> params = new HashMap<>();
                params.put("id", rs.getInt("pets_id"));
                JdbcPet pet = c.named.queryForObject(
                        "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id FROM pets WHERE pets.id=:id",
                        params, new JdbcPetRowMapper());
                params.put("type_id", pet.getTypeId());
                PetType petType = c.named.queryForObject("SELECT id, name FROM types WHERE id= :type_id", params,
                        BeanPropertyRowMapper.newInstance(PetType.class));
                pet.setType(petType);
                params.put("owner_id", pet.getOwnerId());
                Owner owner = c.named.queryForObject(OWNER_COLUMNS + " WHERE id= :owner_id", params,
                        BeanPropertyRowMapper.newInstance(Owner.class));
                pet.setOwner(owner);
                visit.setPet(pet);
                return visit;
            }
        }

        Visit findById(int id) {
            Visit visit;
            try {
                Map<String, Object> params = new HashMap<>();
                params.put("id", id);
                visit = c.named.queryForObject(
                        "SELECT id as visit_id, visits.pet_id as pets_id, visit_date, description FROM visits WHERE id= :id",
                        params, new JdbcVisitRowMapperExt());
            } catch (EmptyResultDataAccessException ex) {
                throw new ObjectRetrievalFailureException(Visit.class, id);
            }
            return visit;
        }
    }

    static Visit visit(Integer petId, LocalDate date, String description) {
        Pet pet = new Pet();
        pet.setId(petId);
        Visit v = new Visit();
        v.setDate(date);
        v.setDescription(description);
        v.setPet(pet);
        return v;
    }

    static void register(Map<String, Scenario> s) {

        // The pilot's first operation: save a new owner, then read it back.
        s.put("jdbc/pilot-owner-save", c -> {
            OwnerRepository repo = new OwnerRepository(c);
            Owner ann = owner(null, "Ann", "Lee", "1 Road", "Town", "5551234567");
            c.note("new-before", ann.isNew());
            c.run("save-new", () -> c.tx.required(() -> {
                repo.save(ann);
                return null;
            }));
            c.note("id-after", ann.getId());
            c.step("find-by-id", () -> c.tx.readOnly(() -> repo.findById(ann.getId())));
            ann.setCity("Elsewhere");
            c.run("save-existing", () -> c.tx.required(() -> {
                repo.save(ann);
                return null;
            }));
            c.step("find-by-last-name", () -> c.tx.readOnly(() -> repo.findByLastName("L")));
            // The insert object is compiled once: a second new owner sends no metadata queries.
            Owner bo = owner(null, "Bo", "Lee", "2 Road", "Town", "5550000000");
            c.run("save-second", () -> repo.save(bo));
            c.note("second-id", bo.getId());
            c.step("find-with-pets", () -> repo.findById(3));
            c.step("find-missing", () -> repo.findById(99));
            // Constraint failures through the same insert object.
            c.run("save-null-telephone", () -> repo.save(owner(null, "No", "Phone", "a", "b", null)));
            c.run("save-long-telephone", () -> repo.save(owner(null, "Long", "Phone", "a", "b", "12345678901")));
        });

        // The pilot's second operation: a visit for a pet that does not
        // exist, inside the service's transaction, which rolls back.
        s.put("jdbc/pilot-visit-rollback", c -> {
            VisitRepository repo = new VisitRepository(c);
            Visit ok = visit(1, LocalDate.of(2024, 5, 6), "checkup");
            c.run("save-visit", () -> c.tx.required(() -> {
                repo.save(ok);
                return null;
            }));
            c.note("visit-id", ok.getId());
            Visit orphan = visit(99, LocalDate.of(2024, 5, 7), "nobody");
            Throwable[] seen = new Throwable[1];
            c.run("save-orphan-visit", () -> {
                try {
                    c.tx.required(() -> {
                        TxScenarios.audit(c, "before-orphan");
                        repo.save(orphan);
                        return null;
                    });
                } catch (DataIntegrityViolationException e) {
                    seen[0] = e;
                    throw e;
                }
            });
            // What the pilot's exception advice reads.
            c.note("message", seen[0] == null ? null : seen[0].getMessage());
            c.note("orphan-id", orphan.getId());
            c.peer("peer-after", TxScenarios.WHATS);
            c.step("find-visit", () -> c.tx.readOnly(() -> repo.findById(ok.getId())));
            c.step("find-missing-visit", () -> repo.findById(999));
            c.step("get-by-id-missing", () -> getById(new OwnerRepository(c).getPetTypes(), PetType.class, 42));
        });

        s.put("jdbc/insert-surface", c -> {
            SimpleJdbcInsert plain = new SimpleJdbcInsert(c.jdbc).withTableName("audit");
            c.note("table-name", plain.getTableName());
            c.note("compiled-before", plain.isCompiled());
            c.note("insert-string-before", plain.getInsertString());
            c.step("execute-map", () -> plain.execute(Map.of("what", "m1")));
            c.note("compiled-after", plain.isCompiled());
            c.note("insert-string", plain.getInsertString());
            c.note("insert-types", plain.getInsertTypes());
            c.step("execute-source", () -> plain.execute(new MapSqlParameterSource("what", "m2")));
            c.step("execute-upper-key", () -> plain.execute(Map.of("WHAT", "m3")));
            c.step("execute-missing-value", () -> plain.execute(Map.of("other", "x")));
            c.run("alter-after-compile", () -> plain.withTableName("entry"));
            c.run("columns-after-compile", () -> plain.usingColumns("what"));
            c.step("key-without-key-columns", () -> plain.executeAndReturnKey(Map.of("what", "m4")));

            SimpleJdbcInsert keyed = new SimpleJdbcInsert(c.dataSource).withTableName("audit").usingGeneratedKeyColumns("id");
            c.step("key-map", () -> keyed.executeAndReturnKey(Map.of("what", "k1")));
            c.step("key-source", () -> keyed.executeAndReturnKey(new MapSqlParameterSource("what", "k2")));
            c.note("keyed-insert-string", keyed.getInsertString());
            c.note("keyed-generated", keyed.getGeneratedKeyNames());
            c.step("key-holder", () -> {
                KeyHolder kh = keyed.executeAndReturnKeyHolder(Map.of("what", "k3"));
                return Arrays.asList(kh.getKey(), kh.getKeys(), kh.getKeyList());
            });
            c.step("key-holder-source", () -> keyed.executeAndReturnKeyHolder(new MapSqlParameterSource("what", "k4")).getKeys());

            SimpleJdbcInsert twoKeys = new SimpleJdbcInsert(c.dataSource).withTableName("entry")
                    .usingGeneratedKeyColumns("id", "created_at");
            Map<String, Object> entry = new LinkedHashMap<>();
            entry.put("account_id", 1);
            entry.put("amount", new BigDecimal("3.25"));
            entry.put("memo", "two");
            c.step("two-keys-holder", () -> twoKeys.executeAndReturnKeyHolder(entry).getKeys());
            c.step("two-keys-number", () -> twoKeys.executeAndReturnKey(entry));
            c.note("two-keys-string", twoKeys.getInsertString());
            c.note("two-keys-types", twoKeys.getInsertTypes());

            SimpleJdbcInsert cols = new SimpleJdbcInsert(c.dataSource).withTableName("account")
                    .usingColumns("id", "owner", "balance");
            c.step("declared-columns", () -> cols.execute(Map.of("id", 10, "owner", "ten", "balance", new BigDecimal("1.50"),
                    "note", "ignored")));
            c.note("declared-string", cols.getInsertString());
            c.note("declared-types", cols.getInsertTypes());
            c.note("declared-names", cols.getColumnNames());
            c.step("declared-duplicate", () -> cols.execute(Map.of("id", 10, "owner", "ten", "balance", BigDecimal.ONE)));

            @SuppressWarnings("unchecked")
            Map<String, Object>[] maps = new Map[] {Map.of("what", "b1"), Map.of("what", "b2"), Map.of("WHAT", "b3")};
            c.step("batch-maps", () -> plain.executeBatch(maps));
            SqlParameterSource[] sources = {new MapSqlParameterSource("what", "b4"), new MapSqlParameterSource("what", "b5")};
            c.step("batch-sources", () -> plain.executeBatch(sources));
            @SuppressWarnings("unchecked")
            Map<String, Object>[] failing = new Map[] {Map.of("id", 20, "owner", "b20", "balance", BigDecimal.ONE),
                    Map.of("id", 1, "owner", "dup", "balance", BigDecimal.ONE)};
            c.step("batch-fails", () -> cols.executeBatch(failing));

            c.run("no-table", () -> new SimpleJdbcInsert(c.dataSource).execute(Map.of("a", 1)));
            c.step("no-metadata-access", () -> new SimpleJdbcInsert(c.dataSource).withTableName("audit")
                    .withoutTableColumnMetaDataAccess().usingColumns("what").execute(Map.of("what", "nm1")));
            c.step("no-metadata-no-columns", () -> new SimpleJdbcInsert(c.dataSource).withTableName("audit")
                    .withoutTableColumnMetaDataAccess().execute(Map.of("what", "nm2")));
            c.step("in-transaction", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "tx-before");
                Number key = new SimpleJdbcInsert(c.dataSource).withTableName("audit").usingGeneratedKeyColumns("id")
                        .executeAndReturnKey(Map.of("what", "tx-insert"));
                throw new TxService.AppRuntimeProblem("rolled back after key " + key);
            }));
            c.peer("peer-end", TxScenarios.WHATS);
        });

        s.put("jdbc/insert-metadata", c -> {
            SimpleJdbcInsert gadget = new SimpleJdbcInsert(c.dataSource).withTableName("gadget").usingGeneratedKeyColumns("id");
            Map<String, Object> g = new LinkedHashMap<>();
            g.put("name", "all-null");
            c.step("gadget-nulls", () -> gadget.executeAndReturnKey(g));
            c.note("gadget-string", gadget.getInsertString());
            c.note("gadget-types", gadget.getInsertTypes());

            // Two tables called gadget: the default schema is chosen.
            SimpleJdbcInsert typed = new SimpleJdbcInsert(c.dataSource).withTableName("gadget")
                    .usingColumns("name", "price", "made", "made_at", "active", "weight", "ratio", "big", "small", "code",
                            "payload", "alarm")
                    .usingGeneratedKeyColumns("id");
            Map<String, Object> v = new LinkedHashMap<>();
            v.put("name", "typed");
            v.put("price", new BigDecimal("12.50"));
            v.put("made", LocalDate.of(2024, 2, 29));
            v.put("made_at", LocalDateTime.of(2024, 2, 29, 13, 45, 10));
            v.put("active", false);
            v.put("weight", 2.5d);
            v.put("ratio", 0.25f);
            v.put("big", 9000000000L);
            v.put("small", (short) 7);
            v.put("code", "abc");
            v.put("payload", new byte[] {1, 2, 3});
            v.put("alarm", java.time.LocalTime.of(6, 30));
            c.step("gadget-typed", () -> typed.executeAndReturnKey(v));
            c.note("typed-string", typed.getInsertString());
            c.note("typed-types", typed.getInsertTypes());
            c.step("gadget-typed-source", () -> typed.executeAndReturnKey(new MapSqlParameterSource(v)));
            // A value of the wrong type for the column's type.
            Map<String, Object> wrong = new LinkedHashMap<>(v);
            wrong.put("made", "not-a-date");
            c.step("gadget-wrong-type", () -> typed.executeAndReturnKey(wrong));
            Map<String, Object> text = new LinkedHashMap<>(v);
            text.put("big", "123");
            text.put("price", "7.5");
            text.put("made", "2024-03-01");
            c.step("gadget-text-values", () -> typed.executeAndReturnKey(text));

            // The mixed-case column comes back as it is stored; unquoted it does not exist.
            Map<String, Object> q = new LinkedHashMap<>();
            q.put("name", "mixed");
            q.put("Qty", 5);
            c.step("mixed-case-column", () -> new SimpleJdbcInsert(c.dataSource).withTableName("gadget")
                    .usingColumns("name", "Qty").execute(q));
            c.step("quoted-identifiers", () -> new SimpleJdbcInsert(c.dataSource).withTableName("gadget")
                    .usingColumns("name", "Qty").usingQuotedIdentifiers().execute(q));
            c.step("quoted-without-columns", () -> new SimpleJdbcInsert(c.dataSource).withTableName("gadget")
                    .usingQuotedIdentifiers().execute(q));

            SimpleJdbcInsert side = new SimpleJdbcInsert(c.dataSource).withSchemaName("side").withTableName("gadget")
                    .usingGeneratedKeyColumns("id");
            c.step("schema-side", () -> side.executeAndReturnKey(Map.of("label", "s1")));
            c.note("side-string", side.getInsertString());
            c.note("side-schema", side.getSchemaName());
            c.step("schema-missing", () -> new SimpleJdbcInsert(c.dataSource).withSchemaName("nosuch").withTableName("gadget")
                    .execute(Map.of("label", "s2")));
            // A table that exists only in another schema is found by name, then not by the insert.
            c.step("only-in-other-schema", () -> new SimpleJdbcInsert(c.dataSource).withTableName("only_here")
                    .execute(Map.of("label", "s3")));
            c.step("no-such-table", () -> new SimpleJdbcInsert(c.dataSource).withTableName("nosuch")
                    .execute(Map.of("a", 1)));
            c.step("no-such-table-keyed", () -> new SimpleJdbcInsert(c.dataSource).withTableName("nosuch")
                    .usingGeneratedKeyColumns("id").executeAndReturnKey(Map.of("a", 1)));
            SimpleJdbcInsert upper = new SimpleJdbcInsert(c.dataSource).withTableName("OWNERS").usingGeneratedKeyColumns("ID");
            Map<String, Object> o = new LinkedHashMap<>();
            o.put("FIRST_NAME", "Up");
            o.put("last_name", "Case");
            o.put("Telephone", "1");
            c.step("upper-case-names", () -> upper.executeAndReturnKey(o));
            c.note("upper-string", upper.getInsertString());
            // Declared columns that include the generated key column.
            c.step("key-among-declared", () -> new SimpleJdbcInsert(c.dataSource).withTableName("audit")
                    .usingColumns("id", "what").usingGeneratedKeyColumns("id")
                    .executeAndReturnKey(Map.of("id", 500, "what", "overlap")));
            c.step("catalog", () -> new SimpleJdbcInsert(c.dataSource).withCatalogName("jago").withSchemaName("public")
                    .withTableName("audit").execute(Map.of("what", "cat")));
        });

        s.put("jdbc/bean-parameter-source", c -> {
            Owner o = owner(7, "Fn", "Ln", "Addr", "City", "123");
            BeanPropertySqlParameterSource ps = new BeanPropertySqlParameterSource(o);
            c.note("readable", Arrays.asList(ps.getReadablePropertyNames()));
            c.note("parameter-names", Arrays.asList(ps.getParameterNames()));
            for (String name : List.of("id", "firstName", "first_name", "FIRSTNAME", "new", "pets", "class", "nothing")) {
                c.note("has-" + name, ps.hasValue(name));
            }
            for (String name : List.of("id", "firstName", "new", "pets", "telephone")) {
                c.step("value-" + name, () -> ps.getValue(name));
                c.note("type-" + name, ps.getSqlType(name));
            }
            c.step("value-nothing", () -> ps.getValue("nothing"));
            c.note("type-nothing", ps.getSqlType("nothing"));
            ps.registerSqlType("telephone", java.sql.Types.CHAR);
            c.note("type-registered", ps.getSqlType("telephone"));
            c.step("update", () -> c.named.update("UPDATE owners SET first_name=:firstName, last_name=:lastName, address=:address, "
                    + "city=:city, telephone=:telephone WHERE id=:id", ps));
            c.step("unknown-param", () -> c.named.update("UPDATE owners SET city = :town WHERE id = :id", ps));
            c.step("boolean-property", () -> c.named.queryForObject("SELECT :new::text || '/' || :id::text", ps, String.class));

            Visit v = visit(3, LocalDate.of(2024, 1, 2), "desc");
            BeanPropertySqlParameterSource vs = new BeanPropertySqlParameterSource(v);
            c.note("visit-readable", Arrays.asList(vs.getReadablePropertyNames()));
            c.note("visit-type-date", vs.getSqlType("date"));
            c.note("visit-type-pet", vs.getSqlType("pet"));
            c.step("nested-property", () -> vs.getValue("pet.id"));
            c.note("has-nested", vs.hasValue("pet.id"));
            c.step("insert-nested", () -> c.named.update(
                    "INSERT INTO visits (pet_id, visit_date, description) VALUES (:pet.id, :date, :description)", vs));
            Gadget gd = new Gadget();
            gd.setName("g");
            gd.setColour(TypeScenarios.Colour.GREEN);
            BeanPropertySqlParameterSource gs = new BeanPropertySqlParameterSource(gd);
            for (String name : List.of("id", "qty", "price", "made", "madeAt", "active", "weight", "big", "small", "colour",
                    "readOnlyNote")) {
                c.note("gadget-type-" + name, gs.getSqlType(name));
            }
            c.step("enum-value", () -> c.named.queryForObject(TypeScenarios.PROBE.replace("?", ":colour"), gs, String.class));
            // A SimpleJdbcInsert matching column names against bean properties.
            SimpleJdbcInsert ins = new SimpleJdbcInsert(c.dataSource).withTableName("gadget").usingGeneratedKeyColumns("id")
                    .usingColumns("name", "price", "made", "made_at", "active", "weight", "big", "small", "code");
            gd.setMadeAt(LocalDateTime.of(2024, 3, 4, 5, 6, 7));
            gd.setPrice(new BigDecimal("9.99"));
            c.step("insert-from-bean", () -> ins.executeAndReturnKey(gs));
        });

        s.put("jdbc/bean-row-mapper", c -> {
            c.step("owners", () -> c.jdbc.query(OWNER_COLUMNS + " ORDER BY id", BeanPropertyRowMapper.newInstance(Owner.class)));
            c.step("types-named", () -> c.named.query("SELECT id, name FROM types ORDER BY name", new HashMap<String, Object>(),
                    BeanPropertyRowMapper.newInstance(PetType.class)));
            c.step("one", () -> c.jdbc.queryForObject(OWNER_COLUMNS + " WHERE id = ?", new BeanPropertyRowMapper<>(Owner.class), 2));
            c.step("none", () -> c.jdbc.queryForObject(OWNER_COLUMNS + " WHERE id = ?", new BeanPropertyRowMapper<>(Owner.class), 99));
            c.step("two", () -> c.jdbc.queryForObject(OWNER_COLUMNS, new BeanPropertyRowMapper<>(Owner.class)));
            // Column names: underscores, case, spaces, and columns with no property.
            c.step("aliases", () -> c.jdbc.queryForObject(
                    "SELECT id AS \"ID\", first_name AS \"firstName\", last_name AS \"LAST_NAME\", address AS \"A d d r e s s\", "
                            + "city AS unknown_column, telephone AS \"Telephone\" FROM owners WHERE id = 1",
                    BeanPropertyRowMapper.newInstance(Owner.class)));
            c.step("duplicate-columns", () -> c.jdbc.queryForObject(
                    "SELECT id, 'first' AS city, 'second' AS city FROM owners WHERE id = 1",
                    BeanPropertyRowMapper.newInstance(Owner.class)));
            String gadgetRow = "SELECT 5 AS id, 'gx' AS name, 3 AS qty, 1.50 AS price, DATE '2024-02-29' AS made, "
                    + "TIMESTAMP '2024-02-29 13:45:10.5' AS made_at, true AS active, 2.5::float8 AS weight, "
                    + "9000000000 AS big, 7::smallint AS small, 'ab'::char(3) AS code, 'RED' AS colour";
            c.step("gadget", () -> c.jdbc.queryForObject(gadgetRow, BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("gadget-read-only-column", () -> c.jdbc.queryForObject("SELECT 1 AS id, 'x' AS read_only_note",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            // Column types that differ from the property types.
            c.step("int-from-text", () -> c.jdbc.queryForObject("SELECT '12' AS id, 34 AS name",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("int-from-bad-text", () -> c.jdbc.queryForObject("SELECT 'twelve' AS id",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("int-from-numeric", () -> c.jdbc.queryForObject("SELECT 12.7 AS id, 3.9 AS qty, 4.5 AS big, 2.5 AS small",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("date-from-timestamp", () -> c.jdbc.queryForObject(
                    "SELECT TIMESTAMP '2024-02-29 23:59:59' AS made, DATE '2024-02-29' AS made_at",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("date-from-text", () -> c.jdbc.queryForObject("SELECT '2024-02-29' AS made",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("enum-unknown", () -> c.jdbc.queryForObject("SELECT 'BLUE' AS colour",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("enum-from-number", () -> c.jdbc.queryForObject("SELECT 1 AS colour",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("boolean-from-text", () -> c.jdbc.queryForObject("SELECT 'yes' AS active",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("boolean-from-int", () -> c.jdbc.queryForObject("SELECT 1 AS active",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            // NULL into primitive and boxed properties.
            c.step("null-boxed", () -> c.jdbc.queryForObject("SELECT 1 AS id, NULL::int AS qty, NULL::text AS name",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("null-primitive-int", () -> c.jdbc.queryForObject("SELECT NULL::int AS id",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("null-primitive-boolean", () -> c.jdbc.queryForObject("SELECT NULL::boolean AS active",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("null-primitive-double", () -> c.jdbc.queryForObject("SELECT NULL::float8 AS weight",
                    BeanPropertyRowMapper.newInstance(Gadget.class)));
            c.step("null-primitive-defaulted", () -> {
                BeanPropertyRowMapper<Gadget> m = new BeanPropertyRowMapper<>(Gadget.class);
                m.setPrimitivesDefaultedForNullValue(true);
                return c.jdbc.queryForObject("SELECT NULL::int AS id, NULL::boolean AS active, 'n' AS name", m);
            });
            // The pilot's JdbcPet: a subclass with primitive properties of its own.
            c.step("jdbc-pet", () -> c.jdbc.query(
                    "SELECT id, name, birth_date, type_id, owner_id FROM pets ORDER BY id",
                    BeanPropertyRowMapper.newInstance(JdbcPet.class)));
            c.step("fully-populated-ok", () -> c.jdbc.queryForObject("SELECT 9 AS id, 'cat' AS name",
                    new BeanPropertyRowMapper<>(PetType.class, true)));
            c.step("fully-populated-missing", () -> c.jdbc.queryForObject("SELECT 9 AS id",
                    new BeanPropertyRowMapper<>(PetType.class, true)));
            c.step("fully-populated-owner", () -> c.jdbc.queryForObject(OWNER_COLUMNS + " WHERE id = 1",
                    new BeanPropertyRowMapper<>(Owner.class, true)));
            c.step("no-default-constructor", () -> c.jdbc.queryForObject("SELECT 'x' AS name",
                    BeanPropertyRowMapper.newInstance(NoDefault.class)));
            BeanPropertyRowMapper<Owner> m = new BeanPropertyRowMapper<>();
            c.step("no-class", () -> c.jdbc.queryForObject(OWNER_COLUMNS + " WHERE id = 1", m));
            m.setMappedClass(Owner.class);
            c.note("mapped-class", m.getMappedClass().getName());
            c.run("same-class-again", () -> m.setMappedClass(Owner.class));
            c.step("after-set-class", () -> c.jdbc.queryForObject(OWNER_COLUMNS + " WHERE id = 1", m));
            c.note("check-fully", m.isCheckFullyPopulated());
            c.note("primitives-defaulted", m.isPrimitivesDefaultedForNullValue());
            c.step("client-query-class", () -> c.client.sql(OWNER_COLUMNS + " WHERE id = :id").param("id", 2)
                    .query(BeanPropertyRowMapper.newInstance(Owner.class)).single());
        });

        s.put("jdbc/one-to-many-extractor", c -> {
            for (int ownerId : new int[] {3, 1, 99}) {
                JdbcPetRowMapper root = new JdbcPetRowMapper();
                JdbcVisitRowMapper child = new JdbcVisitRowMapper();
                c.step("owner-" + ownerId, () -> c.named.query(PETS_AND_VISITS, Map.of("id", ownerId),
                        new JdbcPetVisitExtractor(root, child, null)));
                c.note("root-rows-" + ownerId, root.rows);
                c.note("child-rows-" + ownerId, child.rows);
            }
            // Children of one parent that are not adjacent become separate parents.
            String unordered = "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id, visits.id as visit_id, "
                    + "visit_date, description, visits.pet_id as visits_pet_id FROM pets LEFT OUTER JOIN visits "
                    + "ON pets.id = visits.pet_id ORDER BY visits.id NULLS LAST, pets.id";
            JdbcPetRowMapper root = new JdbcPetRowMapper();
            JdbcVisitRowMapper child = new JdbcVisitRowMapper();
            c.step("unordered", () -> c.jdbc.query(unordered, new JdbcPetVisitExtractor(root, child, ExpectedResults.ANY)));
            c.note("unordered-root-rows", root.rows);
            c.note("unordered-child-rows", child.rows);
            for (ExpectedResults expected : ExpectedResults.values()) {
                for (int ownerId : new int[] {3, 2, 99}) {
                    c.step(expected + "-" + ownerId, () -> c.named.query(PETS_AND_VISITS, Map.of("id", ownerId),
                            new JdbcPetVisitExtractor(new JdbcPetRowMapper(), new JdbcVisitRowMapper(), expected)).size());
                }
            }
            c.step("default-constructor", () -> c.named.query(PETS_AND_VISITS, Map.of("id", 2), new JdbcPetVisitExtractor()));
            c.run("null-root-mapper", () -> new JdbcPetVisitExtractor(null, new JdbcVisitRowMapper(), null));
            c.run("null-child-mapper", () -> new JdbcPetVisitExtractor(new JdbcPetRowMapper(), null, null));
            c.step("in-transaction", () -> c.tx.readOnly(() -> c.named.query(PETS_AND_VISITS, Map.of("id", 3),
                    new JdbcPetVisitExtractor()).size()));
        });

        s.put("jdbc/object-retrieval-failure", c -> {
            ObjectRetrievalFailureException byClass = new ObjectRetrievalFailureException(Owner.class, 7);
            c.note("class-message", byClass.getMessage());
            c.note("class-persistent", byClass.getPersistentClass().getName());
            c.note("class-persistent-name", byClass.getPersistentClassName());
            c.note("class-identifier", byClass.getIdentifier());
            c.note("class-cause", byClass.getCause() == null);
            c.note("class-to-string", byClass.toString());
            ObjectRetrievalFailureException byName = new ObjectRetrievalFailureException("some.Thing", "k-1");
            c.note("name-message", byName.getMessage());
            c.note("name-persistent", byName.getPersistentClass() == null);
            c.note("name-persistent-name", byName.getPersistentClassName());
            c.note("name-identifier", byName.getIdentifier());
            IllegalStateException cause = new IllegalStateException("why");
            ObjectRetrievalFailureException withCause = new ObjectRetrievalFailureException("plain message", cause);
            c.note("cause-message", withCause.getMessage());
            c.note("cause-identifier", withCause.getIdentifier());
            c.note("cause-persistent-name", withCause.getPersistentClassName());
            c.note("cause-root", withCause.getRootCause().toString());
            c.note("cause-most-specific", withCause.getMostSpecificCause().toString());
            ObjectRetrievalFailureException full = new ObjectRetrievalFailureException(Visit.class, 3L, "custom", cause);
            c.note("full-message", full.getMessage());
            c.note("full-identifier", full.getIdentifier());
            ObjectRetrievalFailureException fullName = new ObjectRetrievalFailureException("n.M", null, null, null);
            c.note("full-name-message", fullName.getMessage());
            c.note("full-name-identifier", fullName.getIdentifier());
            c.step("thrown", () -> {
                throw byClass;
            });
            c.step("thrown-in-transaction", () -> c.tx.required(() -> {
                TxScenarios.audit(c, "before-not-found");
                throw new ObjectRetrievalFailureException(Pet.class, 5);
            }));
            c.step("caught-as-data-access", () -> {
                try {
                    throw byName;
                } catch (DataAccessException e) {
                    return e.getClass().getName() + "|" + (e instanceof org.springframework.dao.DataRetrievalFailureException)
                            + "|" + (e instanceof org.springframework.dao.NonTransientDataAccessException);
                }
            });
            c.peer("peer-end", TxScenarios.WHATS);
        });
    }

    /** Collects what the accessors of an exception return. */
    static List<Object> accessors(Throwable t) {
        List<Object> out = new ArrayList<>();
        out.add(t.getClass().getName());
        out.add(t.getMessage());
        out.add(t.getLocalizedMessage());
        out.add(t.toString());
        out.add(t.getCause() == null ? null : t.getCause().toString());
        if (t instanceof org.springframework.core.NestedRuntimeException n) {
            out.add(n.getRootCause() == null ? null : n.getRootCause().toString());
            out.add(n.getMostSpecificCause().toString());
            out.add(n.contains(SQLException.class));
            out.add(n.contains(IllegalStateException.class));
        }
        return out;
    }
}
