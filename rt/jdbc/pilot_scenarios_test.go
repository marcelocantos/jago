// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbc_test

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/tx/dao"
)

// The Go twins of the recorder's PilotScenarios.java: the pilot
// service's JDBC repositories, statement for statement.

const (
	ownerColumns  = "SELECT id, first_name, last_name, address, city, telephone FROM owners"
	petsAndVisits = "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id, " +
		"visits.id as visit_id, visit_date, description, visits.pet_id as visits_pet_id " +
		"FROM pets LEFT OUTER JOIN visits ON pets.id = visits.pet_id WHERE owner_id=:id ORDER BY pets.id"
)

// try runs a body and returns the Java throwable it threw, nil when it
// returned.
func try(body func()) (thrown java.Throwable) {
	defer func() {
		if r := recover(); r != nil {
			if thrown = java.Caught(r); thrown == nil {
				panic(r)
			}
		}
	}()
	body()
	return nil
}

func rethrow(t java.Throwable) { jdbctest.Throw(t) }

func isEmptyResult(t java.Throwable) bool {
	_, ok := t.(interface {
		As_EmptyResultDataAccessException() *dao.EmptyResultDataAccessException
	})
	return ok
}

func params(kv ...any) java.Map {
	m := java.NewHashMap()
	for i := 0; i < len(kv); i += 2 {
		m.Put(kv[i], kv[i+1])
	}
	return m
}

func strs(s ...string) []string { return s }

// getById is the pilot's EntityUtils.getById.
func getById(entities java.Collection, class *java.Class, id int32) any {
	for _, e := range entities.ToArray() {
		if *e.(entity).base().id == id && class.IsInstance(e) {
			return e
		}
	}
	rethrow(dao.NewObjectRetrievalFailure(class, java.BoxInt(id)))
	return nil
}

// ownerRepository is the pilot's JdbcOwnerRepositoryImpl.
type ownerRepository struct {
	c           *Ctx
	insertOwner *jdbc.SimpleJdbcInsert
}

func newOwnerRepository(c *Ctx) *ownerRepository {
	return &ownerRepository{c: c,
		insertOwner: jdbc.NewSimpleJdbcInsert(c.DS).WithTableName("owners").UsingGeneratedKeyColumns(strs("id"))}
}

func (r *ownerRepository) getPetTypes() java.List {
	return r.c.Named.QueryMap(r.c.Th, "SELECT id, name FROM types ORDER BY name", java.NewHashMap(), jdbc.BeanPropertyRowMapper(petTypeClass))
}

func (r *ownerRepository) loadPetsAndVisits(owner *Owner) {
	pets := r.c.Named.QueryExtractMap(r.c.Th, petsAndVisits, params("id", ptrOrNil(owner.id)), newPetVisitExtractor().Extractor()).(java.List)
	petTypes := r.getPetTypes()
	for _, p := range pets.ToArray() {
		pet := p.(*JdbcPet)
		pet.typ = getById(petTypes, petTypeClass, pet.typeId).(*PetType)
		owner.addPet(pet)
	}
}

func (r *ownerRepository) findById(id int32) *Owner {
	var owner *Owner
	if thrown := try(func() {
		owner = r.c.Named.QueryForObjectMap(r.c.Th, ownerColumns+" WHERE id= :id", params("id", I(id)),
			jdbc.BeanPropertyRowMapper(ownerClass)).(*Owner)
	}); thrown != nil {
		if isEmptyResult(thrown) {
			rethrow(dao.NewObjectRetrievalFailure(ownerClass, java.BoxInt(id)))
		}
		rethrow(thrown)
	}
	r.loadPetsAndVisits(owner)
	return owner
}

func (r *ownerRepository) findByLastName(lastName string) java.List {
	owners := r.c.Named.QueryMap(r.c.Th, ownerColumns+" WHERE last_name like :lastName", params("lastName", lastName+"%"),
		jdbc.BeanPropertyRowMapper(ownerClass))
	for _, o := range owners.ToArray() {
		r.loadPetsAndVisits(o.(*Owner))
	}
	return owners
}

func (r *ownerRepository) save(owner *Owner) {
	source := jdbc.NewBeanPropertySqlParameterSource(owner)
	if owner.isNew() {
		key := r.insertOwner.ExecuteAndReturnKeySource(r.c.Th, source)
		owner.id = java.BoxInt(java.NumberInt(key))
	} else {
		r.c.Named.Update(r.c.Th, "UPDATE owners SET first_name=:firstName, last_name=:lastName, address=:address, "+
			"city=:city, telephone=:telephone WHERE id=:id", source)
	}
}

// visitRepository is the pilot's JdbcVisitRepositoryImpl.
type visitRepository struct {
	c           *Ctx
	insertVisit *jdbc.SimpleJdbcInsert
}

func newVisitRepository(c *Ctx) *visitRepository {
	return &visitRepository{c: c,
		insertVisit: jdbc.NewSimpleJdbcInsert(c.DS).WithTableName("visits").UsingGeneratedKeyColumns(strs("id"))}
}

func (r *visitRepository) parameterSource(visit *Visit) *jdbc.MapSqlParameterSource {
	return jdbc.NewMapSqlParameterSource().
		AddValue("id", ptrOrNil(visit.id)).
		AddValue("visit_date", ptrOrNil(visit.date)).
		AddValue("description", java.SAny(visit.description)).
		AddValue("pet_id", ptrOrNil(visit.pet.pet().id))
}

func (r *visitRepository) save(visit *Visit) {
	if visit.isNew() {
		key := r.insertVisit.ExecuteAndReturnKeySource(r.c.Th, r.parameterSource(visit))
		visit.id = java.BoxInt(java.NumberInt(key))
	} else {
		r.c.Named.Update(r.c.Th, "UPDATE visits SET visit_date=:visit_date, description=:description, pet_id=:pet_id WHERE id=:id ",
			r.parameterSource(visit))
	}
}

// mapVisitExt is the pilot's JdbcVisitRowMapperExt.
func (r *visitRepository) mapVisitExt(th *java.Thread, rs *jdbc.ResultSet, rowNum int32) any {
	c := r.c
	visit := newVisit()
	visit.id = java.BoxInt(rs.GetIntL("visit_id"))
	visitDate := rs.GetDateL("visit_date")
	visit.date = jdbc.NewDate(visitDate.GetTime()).ToLocalDate().(*java.LocalDate)
	visit.description = rs.GetStringL("description")
	p := params("id", I(rs.GetIntL("pets_id")))
	pet := c.Named.QueryForObjectMap(th, "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id FROM pets WHERE pets.id=:id",
		p, newJdbcPetRowMapper().MapRow).(*JdbcPet)
	p.Put("type_id", I(pet.typeId))
	pet.typ = c.Named.QueryForObjectMap(th, "SELECT id, name FROM types WHERE id= :type_id", p,
		jdbc.BeanPropertyRowMapper(petTypeClass)).(*PetType)
	p.Put("owner_id", I(pet.ownerId))
	pet.owner = c.Named.QueryForObjectMap(th, ownerColumns+" WHERE id= :owner_id", p, jdbc.BeanPropertyRowMapper(ownerClass)).(*Owner)
	visit.pet = pet
	return visit
}

func (r *visitRepository) findById(id int32) *Visit {
	var visit *Visit
	if thrown := try(func() {
		visit = r.c.Named.QueryForObjectMap(r.c.Th,
			"SELECT id as visit_id, visits.pet_id as pets_id, visit_date, description FROM visits WHERE id= :id",
			params("id", I(id)), r.mapVisitExt).(*Visit)
	}); thrown != nil {
		if isEmptyResult(thrown) {
			rethrow(dao.NewObjectRetrievalFailure(visitClass, java.BoxInt(id)))
		}
		rethrow(thrown)
	}
	return visit
}

func visitFor(petId int32, date string, description string) *Visit {
	pet := newPet()
	pet.id = java.BoxInt(petId)
	v := newVisit()
	v.date = java.LocalDateParse(date)
	v.description = description
	v.pet = pet
	return v
}

// anyOrNil turns a typed nil pointer into Java's null.
func anyOrNil[T any](p *T) any { return ptrOrNil(p) }

var pilotScenarios = map[string]jdbctest.Scenario{
	"jdbc/pilot-owner-save": func(c *Ctx) {
		repo := newOwnerRepository(c)
		ann := ownerOf(nil, "Ann", "Lee", "1 Road", "Town", "5551234567")
		c.Note("new-before", B(ann.isNew()))
		c.Run("save-new", func() {
			c.Tx(jdbctest.Required, func() any {
				repo.save(ann)
				return nil
			})
		})
		c.Note("id-after", anyOrNil(ann.id))
		c.Step("find-by-id", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any { return repo.findById(*ann.id) })
		})
		ann.city = "Elsewhere"
		c.Run("save-existing", func() {
			c.Tx(jdbctest.Required, func() any {
				repo.save(ann)
				return nil
			})
		})
		c.Step("find-by-last-name", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any { return repo.findByLastName("L") })
		})
		bo := ownerOf(nil, "Bo", "Lee", "2 Road", "Town", "5550000000")
		c.Run("save-second", func() { repo.save(bo) })
		c.Note("second-id", anyOrNil(bo.id))
		c.Step("find-with-pets", func() any { return repo.findById(3) })
		c.Step("find-missing", func() any { return repo.findById(99) })
		c.Run("save-null-telephone", func() { repo.save(ownerOf(nil, "No", "Phone", "a", "b", java.NullString)) })
		c.Run("save-long-telephone", func() { repo.save(ownerOf(nil, "Long", "Phone", "a", "b", "12345678901")) })
	},

	"jdbc/pilot-visit-rollback": func(c *Ctx) {
		repo := newVisitRepository(c)
		ok := visitFor(1, "2024-05-06", "checkup")
		c.Run("save-visit", func() {
			c.Tx(jdbctest.Required, func() any {
				repo.save(ok)
				return nil
			})
		})
		c.Note("visit-id", anyOrNil(ok.id))
		orphan := visitFor(99, "2024-05-07", "nobody")
		var seen java.Throwable
		c.Run("save-orphan-visit", func() {
			if thrown := try(func() {
				c.Tx(jdbctest.Required, func() any {
					c.JDBC.UpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", args("before-orphan"))
					repo.save(orphan)
					return nil
				})
			}); thrown != nil {
				if _, isIntegrity := thrown.(interface {
					As_DataIntegrityViolationException() *dao.DataIntegrityViolationException
				}); isIntegrity {
					seen = thrown
				}
				rethrow(thrown)
			}
		})
		// What the pilot's exception advice reads.
		if seen == nil {
			c.Note("message", nil)
		} else {
			c.Note("message", java.SAny(seen.GetMessage()))
		}
		c.Note("orphan-id", anyOrNil(orphan.id))
		c.Peer("peer-after", "SELECT what FROM audit ORDER BY id")
		c.Step("find-visit", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any { return repo.findById(*ok.id) })
		})
		c.Step("find-missing-visit", func() any { return repo.findById(999) })
		c.Step("get-by-id-missing", func() any { return getById(newOwnerRepository(c).getPetTypes(), petTypeClass, 42) })
	},
}

// ints encodes an int[] the way the recorder does.
func ints(v []int32) any { return v }

func strList(v []string) java.List {
	l := java.NewArrayList()
	for _, s := range v {
		l.Add(s)
	}
	return l
}

func insert(c *Ctx) *jdbc.SimpleJdbcInsert { return jdbc.NewSimpleJdbcInsert(c.DS) }

func init() {
	pilotScenarios["jdbc/insert-surface"] = func(c *Ctx) {
		th := c.Th
		plain := jdbc.NewSimpleJdbcInsertTemplate(c.JDBC).WithTableName("audit")
		c.Note("table-name", java.SAny(plain.GetTableName()))
		c.Note("compiled-before", B(plain.IsCompiled()))
		c.Note("insert-string-before", plain.GetInsertString())
		c.Step("execute-map", func() any { return box(plain.Execute(th, mapOf("what", "m1"))) })
		c.Note("compiled-after", B(plain.IsCompiled()))
		c.Note("insert-string", plain.GetInsertString())
		c.Note("insert-types", ints(plain.GetInsertTypes()))
		c.Step("execute-source", func() any { return box(plain.ExecuteSource(th, jdbc.NewMapSqlParameterSourceValue("what", "m2"))) })
		c.Step("execute-upper-key", func() any { return box(plain.Execute(th, mapOf("WHAT", "m3"))) })
		c.Step("execute-missing-value", func() any { return box(plain.Execute(th, mapOf("other", "x"))) })
		c.Run("alter-after-compile", func() { plain.WithTableName("entry") })
		c.Run("columns-after-compile", func() { plain.UsingColumns(strs("what")) })
		c.Step("key-without-key-columns", func() any { return plain.ExecuteAndReturnKey(th, mapOf("what", "m4")) })

		keyed := insert(c).WithTableName("audit").UsingGeneratedKeyColumns(strs("id"))
		c.Step("key-map", func() any { return keyed.ExecuteAndReturnKey(th, mapOf("what", "k1")) })
		c.Step("key-source", func() any {
			return keyed.ExecuteAndReturnKeySource(th, jdbc.NewMapSqlParameterSourceValue("what", "k2"))
		})
		c.Note("keyed-insert-string", keyed.GetInsertString())
		c.Note("keyed-generated", keyed.GetGeneratedKeyNames())
		c.Step("key-holder", func() any {
			kh := keyed.ExecuteAndReturnKeyHolder(th, mapOf("what", "k3"))
			return list(kh.GetKey(), kh.GetKeys(), kh.GetKeyList())
		})
		c.Step("key-holder-source", func() any {
			return keyed.ExecuteAndReturnKeyHolderSource(th, jdbc.NewMapSqlParameterSourceValue("what", "k4")).GetKeys()
		})

		twoKeys := insert(c).WithTableName("entry").UsingGeneratedKeyColumns(strs("id", "created_at"))
		entry := mapOf("account_id", I(1), "amount", BD("3.25"), "memo", "two")
		c.Step("two-keys-holder", func() any { return twoKeys.ExecuteAndReturnKeyHolder(th, entry).GetKeys() })
		c.Step("two-keys-number", func() any { return twoKeys.ExecuteAndReturnKey(th, entry) })
		c.Note("two-keys-string", twoKeys.GetInsertString())
		c.Note("two-keys-types", ints(twoKeys.GetInsertTypes()))

		cols := insert(c).WithTableName("account").UsingColumns(strs("id", "owner", "balance"))
		c.Step("declared-columns", func() any {
			return box(cols.Execute(th, params("id", I(10), "owner", "ten", "balance", BD("1.50"), "note", "ignored")))
		})
		c.Note("declared-string", cols.GetInsertString())
		c.Note("declared-types", ints(cols.GetInsertTypes()))
		c.Note("declared-names", cols.GetColumnNames())
		c.Step("declared-duplicate", func() any {
			return box(cols.Execute(th, params("id", I(10), "owner", "ten", "balance", BD("1"))))
		})

		c.Step("batch-maps", func() any {
			return ints(plain.ExecuteBatch(th, []java.Map{mapOf("what", "b1"), mapOf("what", "b2"), mapOf("WHAT", "b3")}))
		})
		c.Step("batch-sources", func() any {
			return ints(plain.ExecuteBatchSources(th, []jdbc.SqlParameterSource{
				jdbc.NewMapSqlParameterSourceValue("what", "b4"), jdbc.NewMapSqlParameterSourceValue("what", "b5")}))
		})
		c.Step("batch-fails", func() any {
			return ints(cols.ExecuteBatch(th, []java.Map{
				params("id", I(20), "owner", "b20", "balance", BD("1")), params("id", I(1), "owner", "dup", "balance", BD("1"))}))
		})

		c.Run("no-table", func() { insert(c).Execute(th, mapOf("a", I(1))) })
		c.Step("no-metadata-access", func() any {
			return box(insert(c).WithTableName("audit").WithoutTableColumnMetaDataAccess().UsingColumns(strs("what")).
				Execute(th, mapOf("what", "nm1")))
		})
		c.Step("no-metadata-no-columns", func() any {
			return box(insert(c).WithTableName("audit").WithoutTableColumnMetaDataAccess().Execute(th, mapOf("what", "nm2")))
		})
		c.Step("in-transaction", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.JDBC.UpdateArgs(th, "INSERT INTO audit (what) VALUES (?)", args("tx-before"))
				key := insert(c).WithTableName("audit").UsingGeneratedKeyColumns(strs("id")).ExecuteAndReturnKey(th, mapOf("what", "tx-insert"))
				jdbctest.Throw(jdbctest.New[jdbctest.AppRuntimeProblem]("rolled back after key " + java.ToString(key)))
				return nil
			})
		})
		c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
	}

	pilotScenarios["jdbc/insert-metadata"] = func(c *Ctx) {
		th := c.Th
		gadget := insert(c).WithTableName("gadget").UsingGeneratedKeyColumns(strs("id"))
		c.Step("gadget-nulls", func() any { return gadget.ExecuteAndReturnKey(th, mapOf("name", "all-null")) })
		c.Note("gadget-string", gadget.GetInsertString())
		c.Note("gadget-types", ints(gadget.GetInsertTypes()))

		typed := insert(c).WithTableName("gadget").
			UsingColumns(strs("name", "price", "made", "made_at", "active", "weight", "ratio", "big", "small", "code", "payload", "alarm")).
			UsingGeneratedKeyColumns(strs("id"))
		values := func() java.Map {
			return mapOf("name", "typed", "price", BD("12.50"), "made", jdbctest.LocalDate("2024-02-29"),
				"made_at", jdbctest.LocalDateTime("2024-02-29T13:45:10"), "active", B(false), "weight", java.BoxDouble(2.5),
				"ratio", java.BoxFloat(0.25), "big", L(9000000000), "small", java.BoxShort(7), "code", "abc",
				"payload", []int8{1, 2, 3}, "alarm", jdbctest.LocalTime("06:30"))
		}
		v := values()
		c.Step("gadget-typed", func() any { return typed.ExecuteAndReturnKey(th, v) })
		c.Note("typed-string", typed.GetInsertString())
		c.Note("typed-types", ints(typed.GetInsertTypes()))
		c.Step("gadget-typed-source", func() any { return typed.ExecuteAndReturnKeySource(th, jdbc.NewMapSqlParameterSourceMap(v)) })
		wrong := values()
		wrong.Put("made", "not-a-date")
		c.Step("gadget-wrong-type", func() any { return typed.ExecuteAndReturnKey(th, wrong) })
		texts := values()
		texts.Put("big", "123")
		texts.Put("price", "7.5")
		texts.Put("made", "2024-03-01")
		c.Step("gadget-text-values", func() any { return typed.ExecuteAndReturnKey(th, texts) })

		q := mapOf("name", "mixed", "Qty", I(5))
		c.Step("mixed-case-column", func() any {
			return box(insert(c).WithTableName("gadget").UsingColumns(strs("name", "Qty")).Execute(th, q))
		})
		c.Step("quoted-identifiers", func() any {
			return box(insert(c).WithTableName("gadget").UsingColumns(strs("name", "Qty")).UsingQuotedIdentifiers().Execute(th, q))
		})
		c.Step("quoted-without-columns", func() any {
			return box(insert(c).WithTableName("gadget").UsingQuotedIdentifiers().Execute(th, q))
		})

		side := insert(c).WithSchemaName("side").WithTableName("gadget").UsingGeneratedKeyColumns(strs("id"))
		c.Step("schema-side", func() any { return side.ExecuteAndReturnKey(th, mapOf("label", "s1")) })
		c.Note("side-string", side.GetInsertString())
		c.Note("side-schema", java.SAny(side.GetSchemaName()))
		c.Step("schema-missing", func() any {
			return box(insert(c).WithSchemaName("nosuch").WithTableName("gadget").Execute(th, mapOf("label", "s2")))
		})
		c.Step("only-in-other-schema", func() any {
			return box(insert(c).WithTableName("only_here").Execute(th, mapOf("label", "s3")))
		})
		c.Step("no-such-table", func() any { return box(insert(c).WithTableName("nosuch").Execute(th, mapOf("a", I(1)))) })
		c.Step("no-such-table-keyed", func() any {
			return insert(c).WithTableName("nosuch").UsingGeneratedKeyColumns(strs("id")).ExecuteAndReturnKey(th, mapOf("a", I(1)))
		})
		upper := insert(c).WithTableName("OWNERS").UsingGeneratedKeyColumns(strs("ID"))
		o := mapOf("FIRST_NAME", "Up", "last_name", "Case", "Telephone", "1")
		c.Step("upper-case-names", func() any { return upper.ExecuteAndReturnKey(th, o) })
		c.Note("upper-string", upper.GetInsertString())
		c.Step("key-among-declared", func() any {
			return insert(c).WithTableName("audit").UsingColumns(strs("id", "what")).UsingGeneratedKeyColumns(strs("id")).
				ExecuteAndReturnKey(th, params("id", I(500), "what", "overlap"))
		})
		c.Step("catalog", func() any {
			return box(insert(c).WithCatalogName("jago").WithSchemaName("public").WithTableName("audit").Execute(th, mapOf("what", "cat")))
		})
	}

	pilotScenarios["jdbc/bean-parameter-source"] = func(c *Ctx) {
		th := c.Th
		o := ownerOf(java.BoxInt(7), "Fn", "Ln", "Addr", "City", "123")
		ps := jdbc.NewBeanPropertySqlParameterSource(o)
		c.Note("readable", strList(ps.GetReadablePropertyNames()))
		c.Note("parameter-names", strList(ps.GetParameterNames()))
		for _, name := range strs("id", "firstName", "first_name", "FIRSTNAME", "new", "pets", "class", "nothing") {
			c.Note("has-"+name, B(ps.HasValue(name)))
		}
		for _, name := range strs("id", "firstName", "new", "pets", "telephone") {
			c.Step("value-"+name, func() any { return ps.GetValue(name) })
			c.Note("type-"+name, I(ps.GetSqlType(name)))
		}
		c.Step("value-nothing", func() any { return ps.GetValue("nothing") })
		c.Note("type-nothing", I(ps.GetSqlType("nothing")))
		ps.RegisterSqlType("telephone", jdbc.TypesChar)
		c.Note("type-registered", I(ps.GetSqlType("telephone")))
		c.Step("update", func() any {
			return box(c.Named.Update(th, "UPDATE owners SET first_name=:firstName, last_name=:lastName, address=:address, "+
				"city=:city, telephone=:telephone WHERE id=:id", ps))
		})
		c.Step("unknown-param", func() any { return box(c.Named.Update(th, "UPDATE owners SET city = :town WHERE id = :id", ps)) })
		c.Step("boolean-property", func() any {
			return c.Named.QueryForObjectType(th, "SELECT :new::text || '/' || :id::text", ps, stringClass)
		})

		v := visitFor(3, "2024-01-02", "desc")
		vs := jdbc.NewBeanPropertySqlParameterSource(v)
		c.Note("visit-readable", strList(vs.GetReadablePropertyNames()))
		c.Note("visit-type-date", I(vs.GetSqlType("date")))
		c.Note("visit-type-pet", I(vs.GetSqlType("pet")))
		c.Step("nested-property", func() any { return vs.GetValue("pet.id") })
		c.Note("has-nested", B(vs.HasValue("pet.id")))
		c.Step("insert-nested", func() any {
			return box(c.Named.Update(th, "INSERT INTO visits (pet_id, visit_date, description) VALUES (:pet.id, :date, :description)", vs))
		})
		gd := newGadget()
		gd.name = "g"
		gd.colour = jdbctest.ColourGreen
		gs := jdbc.NewBeanPropertySqlParameterSource(gd)
		for _, name := range strs("id", "qty", "price", "made", "madeAt", "active", "weight", "big", "small", "colour", "readOnlyNote") {
			c.Note("gadget-type-"+name, I(gs.GetSqlType(name)))
		}
		c.Step("enum-value", func() any {
			return c.Named.QueryForObjectType(th, "SELECT pg_typeof(v)::text || '|' || coalesce(v::text, '<null>') FROM (SELECT :colour AS v) t", gs, stringClass)
		})
		ins := insert(c).WithTableName("gadget").UsingGeneratedKeyColumns(strs("id")).
			UsingColumns(strs("name", "price", "made", "made_at", "active", "weight", "big", "small", "code"))
		gd.madeAt = java.LocalDateTimeParse("2024-03-04T05:06:07")
		gd.price = java.NewBigDecimalString("9.99")
		c.Step("insert-from-bean", func() any { return ins.ExecuteAndReturnKeySource(th, gs) })
	}

	pilotScenarios["jdbc/bean-row-mapper"] = func(c *Ctx) {
		th := c.Th
		one := func(sql string, m jdbc.RowMapper) any { return c.JDBC.QueryForObject(th, sql, m) }
		gadgetRow := func(name, sql string) {
			c.Step(name, func() any { return one(sql, jdbc.BeanPropertyRowMapper(gadgetClass)) })
		}
		c.Step("owners", func() any {
			return c.JDBC.Query(th, ownerColumns+" ORDER BY id", jdbc.BeanPropertyRowMapper(ownerClass))
		})
		c.Step("types-named", func() any {
			return c.Named.QueryMap(th, "SELECT id, name FROM types ORDER BY name", java.NewHashMap(), jdbc.BeanPropertyRowMapper(petTypeClass))
		})
		c.Step("one", func() any {
			return c.JDBC.QueryForObjectArgs(th, ownerColumns+" WHERE id = ?", jdbc.BeanPropertyRowMapper(ownerClass), args(I(2)))
		})
		c.Step("none", func() any {
			return c.JDBC.QueryForObjectArgs(th, ownerColumns+" WHERE id = ?", jdbc.BeanPropertyRowMapper(ownerClass), args(I(99)))
		})
		c.Step("two", func() any { return one(ownerColumns, jdbc.BeanPropertyRowMapper(ownerClass)) })
		c.Step("aliases", func() any {
			return one(`SELECT id AS "ID", first_name AS "firstName", last_name AS "LAST_NAME", address AS "A d d r e s s", `+
				`city AS unknown_column, telephone AS "Telephone" FROM owners WHERE id = 1`, jdbc.BeanPropertyRowMapper(ownerClass))
		})
		c.Step("duplicate-columns", func() any {
			return one("SELECT id, 'first' AS city, 'second' AS city FROM owners WHERE id = 1", jdbc.BeanPropertyRowMapper(ownerClass))
		})
		gadgetRow("gadget", "SELECT 5 AS id, 'gx' AS name, 3 AS qty, 1.50 AS price, DATE '2024-02-29' AS made, "+
			"TIMESTAMP '2024-02-29 13:45:10.5' AS made_at, true AS active, 2.5::float8 AS weight, "+
			"9000000000 AS big, 7::smallint AS small, 'ab'::char(3) AS code, 'RED' AS colour")
		gadgetRow("gadget-read-only-column", "SELECT 1 AS id, 'x' AS read_only_note")
		gadgetRow("int-from-text", "SELECT '12' AS id, 34 AS name")
		gadgetRow("int-from-bad-text", "SELECT 'twelve' AS id")
		gadgetRow("int-from-numeric", "SELECT 12.7 AS id, 3.9 AS qty, 4.5 AS big, 2.5 AS small")
		gadgetRow("date-from-timestamp", "SELECT TIMESTAMP '2024-02-29 23:59:59' AS made, DATE '2024-02-29' AS made_at")
		gadgetRow("date-from-text", "SELECT '2024-02-29' AS made")
		gadgetRow("enum-unknown", "SELECT 'BLUE' AS colour")
		gadgetRow("enum-from-number", "SELECT 1 AS colour")
		gadgetRow("boolean-from-text", "SELECT 'yes' AS active")
		gadgetRow("boolean-from-int", "SELECT 1 AS active")
		gadgetRow("null-boxed", "SELECT 1 AS id, NULL::int AS qty, NULL::text AS name")
		gadgetRow("null-primitive-int", "SELECT NULL::int AS id")
		gadgetRow("null-primitive-boolean", "SELECT NULL::boolean AS active")
		gadgetRow("null-primitive-double", "SELECT NULL::float8 AS weight")
		c.Step("null-primitive-defaulted", func() any {
			m := jdbc.NewBeanPropertyMapperClass(gadgetClass)
			m.SetPrimitivesDefaultedForNullValue(true)
			return one("SELECT NULL::int AS id, NULL::boolean AS active, 'n' AS name", m.MapRow)
		})
		c.Step("jdbc-pet", func() any {
			return c.JDBC.Query(th, "SELECT id, name, birth_date, type_id, owner_id FROM pets ORDER BY id", jdbc.BeanPropertyRowMapper(jdbcPetClass))
		})
		c.Step("fully-populated-ok", func() any {
			return one("SELECT 9 AS id, 'cat' AS name", jdbc.BeanPropertyRowMapperChecked(petTypeClass, true))
		})
		c.Step("fully-populated-missing", func() any {
			return one("SELECT 9 AS id", jdbc.BeanPropertyRowMapperChecked(petTypeClass, true))
		})
		c.Step("fully-populated-owner", func() any {
			return one(ownerColumns+" WHERE id = 1", jdbc.BeanPropertyRowMapperChecked(ownerClass, true))
		})
		c.Step("no-default-constructor", func() any { return one("SELECT 'x' AS name", jdbc.BeanPropertyRowMapper(noDefaultClass)) })
		m := jdbc.NewBeanPropertyMapper()
		c.Step("no-class", func() any { return one(ownerColumns+" WHERE id = 1", m.MapRow) })
		m.SetMappedClass(ownerClass)
		c.Note("mapped-class", m.GetMappedClass().GetName())
		c.Run("same-class-again", func() { m.SetMappedClass(ownerClass) })
		c.Step("after-set-class", func() any { return one(ownerColumns+" WHERE id = 1", m.MapRow) })
		c.Note("check-fully", B(m.IsCheckFullyPopulated()))
		c.Note("primitives-defaulted", B(m.IsPrimitivesDefaultedForNullValue()))
		c.Step("client-query-class", func() any {
			return c.Client.Sql(ownerColumns+" WHERE id = :id").ParamName("id", I(2)).
				QueryMapper(jdbc.BeanPropertyRowMapper(ownerClass)).Single(th)
		})
	}

	pilotScenarios["jdbc/one-to-many-extractor"] = func(c *Ctx) {
		th := c.Th
		for _, ownerId := range []int32{3, 1, 99} {
			root, child := newJdbcPetRowMapper(), newJdbcVisitRowMapper()
			suffix := java.IntToString(ownerId)
			c.Step("owner-"+suffix, func() any {
				return c.Named.QueryExtractMap(th, petsAndVisits, mapOf("id", I(ownerId)), newPetVisitExtractorWith(root, child, nil).Extractor())
			})
			c.Note("root-rows-"+suffix, root.rows)
			c.Note("child-rows-"+suffix, child.rows)
		}
		unordered := "SELECT pets.id as pets_id, name, birth_date, type_id, owner_id, visits.id as visit_id, " +
			"visit_date, description, visits.pet_id as visits_pet_id FROM pets LEFT OUTER JOIN visits " +
			"ON pets.id = visits.pet_id ORDER BY visits.id NULLS LAST, pets.id"
		root, child := newJdbcPetRowMapper(), newJdbcVisitRowMapper()
		c.Step("unordered", func() any {
			return c.JDBC.QueryExtract(th, unordered, newPetVisitExtractorWith(root, child, jdbc.ExpectedResultsAny).Extractor())
		})
		c.Note("unordered-root-rows", root.rows)
		c.Note("unordered-child-rows", child.rows)
		for _, expected := range jdbc.ExpectedResultsValues() {
			for _, ownerId := range []int32{3, 2, 99} {
				c.Step(expected.ToString()+"-"+java.IntToString(ownerId), func() any {
					return box(c.Named.QueryExtractMap(th, petsAndVisits, mapOf("id", I(ownerId)),
						newPetVisitExtractorWith(newJdbcPetRowMapper(), newJdbcVisitRowMapper(), expected).Extractor()).(java.List).Size())
				})
			}
		}
		c.Step("default-constructor", func() any {
			return c.Named.QueryExtractMap(th, petsAndVisits, mapOf("id", I(2)), newPetVisitExtractor().Extractor())
		})
		c.Run("null-root-mapper", func() { newPetVisitExtractorWith(nil, newJdbcVisitRowMapper(), nil) })
		c.Run("null-child-mapper", func() { newPetVisitExtractorWith(newJdbcPetRowMapper(), nil, nil) })
		c.Step("in-transaction", func() any {
			return c.Tx(jdbctest.ReadOnly, func() any {
				return box(c.Named.QueryExtractMap(th, petsAndVisits, mapOf("id", I(3)), newPetVisitExtractor().Extractor()).(java.List).Size())
			})
		})
	}

	pilotScenarios["jdbc/object-retrieval-failure"] = func(c *Ctx) {
		throwableText := func(t java.Throwable) any {
			if t == nil {
				return nil
			}
			return t.ToString()
		}
		byClass := dao.NewObjectRetrievalFailure(ownerClass, I(7))
		c.Note("class-message", java.SAny(byClass.GetMessage()))
		c.Note("class-persistent", byClass.GetPersistentClass().GetName())
		c.Note("class-persistent-name", java.SAny(byClass.GetPersistentClassName()))
		c.Note("class-identifier", byClass.GetIdentifier())
		c.Note("class-cause", B(byClass.GetCause() == nil))
		c.Note("class-to-string", byClass.ToString())
		byName := java.New2((*dao.ObjectRetrievalFailureException).InitNameIdentifier, "some.Thing", any("k-1"))
		c.Note("name-message", java.SAny(byName.GetMessage()))
		c.Note("name-persistent", B(byName.GetPersistentClass() == nil))
		c.Note("name-persistent-name", java.SAny(byName.GetPersistentClassName()))
		c.Note("name-identifier", byName.GetIdentifier())
		cause := java.Throwable(java.NewIllegalStateException("why"))
		withCause := dao.NewCause[dao.ObjectRetrievalFailureException]("plain message", cause)
		c.Note("cause-message", java.SAny(withCause.GetMessage()))
		c.Note("cause-identifier", withCause.GetIdentifier())
		c.Note("cause-persistent-name", java.SAny(withCause.GetPersistentClassName()))
		c.Note("cause-root", throwableText(withCause.GetRootCause()))
		c.Note("cause-most-specific", throwableText(withCause.GetMostSpecificCause()))
		full := &dao.ObjectRetrievalFailureException{}
		full.SetSelf(full)
		full.InitClassIdentifierMessageCause(visitClass, L(3), "custom", cause)
		c.Note("full-message", java.SAny(full.GetMessage()))
		c.Note("full-identifier", full.GetIdentifier())
		fullName := &dao.ObjectRetrievalFailureException{}
		fullName.SetSelf(fullName)
		fullName.InitNameIdentifierMessageCause("n.M", nil, java.NullString, nil)
		c.Note("full-name-message", java.SAny(fullName.GetMessage()))
		c.Note("full-name-identifier", fullName.GetIdentifier())
		c.Step("thrown", func() any {
			jdbctest.Throw(byClass)
			return nil
		})
		c.Step("thrown-in-transaction", func() any {
			return c.Tx(jdbctest.Required, func() any {
				c.JDBC.UpdateArgs(c.Th, "INSERT INTO audit (what) VALUES (?)", args("before-not-found"))
				jdbctest.Throw(dao.NewObjectRetrievalFailure(petClass, I(5)))
				return nil
			})
		})
		c.Step("caught-as-data-access", func() any {
			thrown := try(func() { jdbctest.Throw(byName) })
			_, isData := thrown.(interface {
				As_DataAccessException() *dao.DataAccessException
			})
			if !isData {
				rethrow(thrown)
			}
			_, isRetrieval := thrown.(interface {
				As_DataRetrievalFailureException() *dao.DataRetrievalFailureException
			})
			_, isNonTransient := thrown.(interface {
				As_NonTransientDataAccessException() *dao.NonTransientDataAccessException
			})
			return java.GetClass(thrown).GetName() + "|" + boolText(isRetrieval) + "|" + boolText(isNonTransient)
		})
		c.Peer("peer-end", "SELECT what FROM audit ORDER BY id")
	}
}
