// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package recorder

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/json"
	jt "github.com/marcelocantos/jago/rt/json/jsontest"
	rec "github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webtest"
)

// The pilot-shaped part of the recorder (package recorder.pilot): the
// controller whose mappings come from an interface, its advice, and
// the custom constraint validator.

const pilotPkg = "recorder.pilot."

// thread stands in for *java.Thread: the slots are what rt/web uses.
type thread struct{ slots map[any]any }

func (t *thread) Get(key any) any    { return t.slots[key] }
func (t *thread) Set(key, value any) { t.slots[key] = value }

// NewThread makes a request's logical thread.
func NewThread(context.Context) any { return &thread{slots: map[any]any{}} }

func date(y, m, d int) *jt.LocalDate {
	return &jt.LocalDate{DateParts: json.DateParts{Year: y, Month: m, Day: d}}
}

func box(i int32) *int32 { return &i }

// location is ThingController.location.
func location(c *web.Ctx, collection string, id *int32) string {
	return web.FromCurrentContextPath(c.Thread).Path("/api/{collection}/{id}").BuildAndExpand(collection, id).GetPath()
}

func sampleThing(id int32, lastName string) *rec.ThingDto {
	return &rec.ThingDto{
		FirstName: "George", LastName: lastName, Address: "110 W. Liberty St.", City: "Madison", Telephone: "6085551023",
		Id: box(id),
		Parts: jt.List(&rec.PartDto{
			Name: "Leo", BirthDate: date(2010, 9, 7), Id: box(1), ThingId: box(id), Notes: jt.List(),
		}),
	}
}

func entityOf(body any, headers *web.HttpHeaders, status int) *web.ResponseEntity {
	return web.EntityOf(body, headers, status)
}

// pilotMethods are ThingController's methods; ids is its counter.
func pilotMethods() map[string]m {
	ids := int32(10)
	next := func() *int32 {
		ids++
		return box(ids)
	}
	return map[string]m{
		pilotPkg + "ThingController.listThings": func(_ *c, a []any) any {
			things := jt.List()
			lastName := str(a[0])
			switch {
			case lastName == null:
				things.Add(sampleThing(1, "Franklin"))
				things.Add(sampleThing(2, "Davis"))
			case lastName == "Franklin":
				things.Add(sampleThing(1, "Franklin"))
			}
			if len(things.Elems) == 0 {
				return entityOf(nil, nil, 404)
			}
			return entityOf(things, nil, 200)
		},
		pilotPkg + "ThingController.getThing": func(_ *c, a []any) any {
			id := *a[0].(*int32)
			if id > 100 {
				return entityOf(nil, nil, 404)
			}
			return entityOf(sampleThing(id, "Franklin"), nil, 200)
		},
		pilotPkg + "ThingController.addThing": func(ctx *c, a []any) any {
			fields := a[0].(*rec.ThingFieldsDto)
			headers := web.NewHttpHeaders()
			t := &rec.ThingDto{
				FirstName: fields.FirstName, LastName: fields.LastName, Address: fields.Address, City: fields.City,
				Telephone: fields.Telephone, Parts: jt.List(),
			}
			t.Id = next()
			headers.Set("Location", location(ctx, "things", t.Id))
			return entityOf(t, headers, 201)
		},
		pilotPkg + "ThingController.addNote": func(ctx *c, a []any) any {
			partID, fields := a[1].(*int32), a[2].(*rec.NoteFieldsDto)
			if *partID >= 900 {
				panic(thrown("org.springframework.dao.DataIntegrityViolationException", "PreparedStatementCallback; SQL [insert into notes (part_id) values (?)]; "+
					"insert or update on table \"notes\" violates foreign key constraint \"fk_notes_parts\""))
			}
			headers := web.NewHttpHeaders()
			n := &rec.NoteDto{Id: next(), PartId: partID, Date: fields.Date, Description: fields.Description}
			headers.Set("Location", location(ctx, "notes", n.Id))
			return entityOf(n, headers, 201)
		},
		pilotPkg + "ThingController.addPart": func(ctx *c, a []any) any {
			thingID, part := a[0].(*int32), a[1].(*rec.PartDto)
			headers := web.NewHttpHeaders()
			part.Id = next()
			part.ThingId = thingID
			headers.Set("Location", location(ctx, "parts", part.Id))
			return entityOf(part, headers, 201)
		},
		// The interface's default method, which the controller leaves alone.
		pilotPkg + "ThingsApi.deleteThing": func(*c, []any) any { return entityOf(nil, nil, 501) },
	}
}

func init() {
	for class, super := range map[string]string{
		"org.springframework.dao.DataIntegrityViolationException": "org.springframework.dao.NonTransientDataAccessException",
		"org.springframework.dao.NonTransientDataAccessException": "org.springframework.dao.DataAccessException",
		"org.springframework.dao.DataAccessException":             "org.springframework.core.NestedRuntimeException",
		"org.springframework.core.NestedRuntimeException":         lang + "RuntimeException",
	} {
		superclass[class] = super
	}
}

// ---- PilotAdvice

const (
	errorUnexpected    = "An unexpected error occurred while processing your request"
	errorDataIntegrity = "The requested resource could not be processed due to a data constraint violation"
	errorInvalid       = "The request contains invalid or missing parameters"
)

func instant(text string) *jt.Instant {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		panic(err)
	}
	return &jt.Instant{InstantParts: json.InstantParts{Seconds: t.Unix(), Nanos: t.Nanosecond()}}
}

func detailBuild(ex any, status int, url string, detail string) *web.ProblemDetail {
	p := web.ProblemForStatus(status)
	p.Type = url
	p.Title = simpleName(className(ex))
	p.Detail = detail
	p.SetProperty("timestamp", instant("2024-11-23T13:59:21.382040700Z"))
	p.SetProperty("schemaValidationErrors", jt.List())
	return p
}

// objectsToString is Objects.toString(Object, String) for the values a
// field error rejects.
func objectsToString(v any, ifNull string) string {
	switch x := v.(type) {
	case nil:
		return ifNull
	case string:
		if x == null {
			return ifNull
		}
		return x
	case *jt.LocalDate:
		if x == nil {
			return ifNull
		}
		return dateString(x.DateParts)
	case *jt.Collection:
		if x == nil {
			return ifNull
		}
		parts := make([]string, len(x.Elems))
		for i, e := range x.Elems {
			parts[i] = objectsToString(e, "null")
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return valueOf(v)
}

func pilotHandlers() map[string]webtest.Handler {
	return map[string]webtest.Handler{
		pilotPkg + "PilotAdvice.handleGeneralException": func(ctx *c, ex any) any {
			request, _ := ctx.Servlet()
			p := detailBuild(ex, 500, request.GetRequestURL(), errorUnexpected)
			p.SetProperty("where", request.GetMethod()+" "+request.GetRequestURI())
			return web.EntityStatus(500).Body(p)
		},
		pilotPkg + "PilotAdvice.handleDataIntegrityViolationException": func(ctx *c, ex any) any {
			request, _ := ctx.Servlet()
			return web.EntityStatus(404).Body(detailBuild(ex, 404, request.GetRequestURL(), errorDataIntegrity))
		},
		pilotPkg + "PilotAdvice.handleMethodArgumentNotValidException": func(ctx *c, ex any) any {
			request, _ := ctx.Servlet()
			e := ex.(*web.MethodArgumentNotValidException)
			p := detailBuild(ex, 400, request.GetRequestURL(), errorInvalid)
			if errs := e.GetBindingResult().GetFieldErrors(); len(errs) > 0 {
				list := jt.List()
				for _, fe := range errs {
					rejected := objectsToString(fe.RejectedValue, "null")
					message := fmt.Sprintf("Field '%s' %s (rejected value: %s)", fe.Field, fe.DefaultMessage, rejected)
					dto := &rec.ValidationMessageDto{Message: message, AdditionalProperties: &jt.Map{Class: "java.util.HashMap"}}
					dto.AdditionalProperties.Put("field", fe.Field)
					dto.AdditionalProperties.Put("rejectedValue", rejected)
					dto.AdditionalProperties.Put("defaultMessage", fe.DefaultMessage)
					list.Add(dto)
				}
				p.SetProperty("schemaValidationErrors", list)
			}
			return web.EntityStatus(400).Body(p)
		},
	}
}

// ---- AgeValidator

// today is LocalDate.now() for the validator.
var today = func() json.DateParts {
	now := time.Now().UTC()
	return json.DateParts{Year: now.Year(), Month: int(now.Month()), Day: now.Day()}
}

func before(a, b json.DateParts) bool { return a.EpochDay() < b.EpochDay() }

// ageValidatorIsValid is AgeValidator.isValid.
func ageValidatorIsValid(_ any, value any, context *web.ConstraintValidatorContext) bool {
	birthDate, _ := value.(*jt.LocalDate)
	if birthDate == nil {
		return true
	}
	now := today()
	if before(now, birthDate.DateParts) {
		context.DisableDefaultConstraintViolation()
		context.BuildConstraintViolationWithTemplate("Birth date cannot be in the future").AddConstraintViolation()
		return false
	}
	fifty := now
	fifty.Year -= 50
	if before(birthDate.DateParts, fifty) {
		context.DisableDefaultConstraintViolation()
		context.BuildConstraintViolationWithTemplate("Birth date cannot be older than 50 years").AddConstraintViolation()
		return false
	}
	return birthDate.Year != 2000
}

// CustomValidators are the application's ConstraintValidator classes.
func CustomValidators(class string) web.CustomValidator {
	if class == pilotPkg+"AgeValidator" {
		return ageValidatorIsValid
	}
	return nil
}
