// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.pilot;

import jakarta.validation.Valid;
import jakarta.validation.constraints.Min;
import java.util.List;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.validation.annotation.Validated;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;
import org.springframework.web.bind.annotation.RequestParam;

/**
 * The shape an OpenAPI generator gives an API: the mappings, the binding
 * annotations and the constraints all sit on an interface the controller
 * implements, under a class-level @Validated.
 */
@Validated
public interface ThingsApi {
    String PATH_ADD_THING = "/things";

    @RequestMapping(method = RequestMethod.POST, value = ThingsApi.PATH_ADD_THING,
            produces = {"application/json"}, consumes = {"application/json"})
    default @Valid ResponseEntity<ThingDto> addThing(@Valid @RequestBody ThingFieldsDto thingFieldsDto) {
        return new ResponseEntity<>(HttpStatus.NOT_IMPLEMENTED);
    }

    String PATH_ADD_NOTE = "/things/{thingId}/parts/{partId}/notes";

    @RequestMapping(method = RequestMethod.POST, value = ThingsApi.PATH_ADD_NOTE,
            produces = {"application/json"}, consumes = {"application/json"})
    default @Valid ResponseEntity<NoteDto> addNote(
            @Min(value = 0) @PathVariable("thingId") Integer thingId,
            @Min(value = 0) @PathVariable("partId") Integer partId,
            @Valid @RequestBody NoteFieldsDto noteFieldsDto) {
        return new ResponseEntity<>(HttpStatus.NOT_IMPLEMENTED);
    }

    String PATH_LIST_THINGS = "/things";

    @RequestMapping(method = RequestMethod.GET, value = ThingsApi.PATH_LIST_THINGS, produces = {"application/json"})
    default @Valid ResponseEntity<List<@Valid ThingDto>> listThings(
            @Valid @RequestParam(value = "lastName", required = false) String lastName) {
        return new ResponseEntity<>(HttpStatus.NOT_IMPLEMENTED);
    }

    String PATH_GET_THING = "/things/{thingId}";

    @RequestMapping(method = RequestMethod.GET, value = ThingsApi.PATH_GET_THING, produces = {"application/json"})
    default @Valid ResponseEntity<ThingDto> getThing(@Min(value = 0) @PathVariable("thingId") Integer thingId) {
        return new ResponseEntity<>(HttpStatus.NOT_IMPLEMENTED);
    }

    String PATH_ADD_PART = "/things/{thingId}/parts";

    @RequestMapping(method = RequestMethod.POST, value = ThingsApi.PATH_ADD_PART,
            produces = {"application/json"}, consumes = {"application/json"})
    default @Valid ResponseEntity<PartDto> addPart(
            @Min(value = 0) @PathVariable("thingId") Integer thingId,
            @Valid @RequestBody PartDto partDto) {
        return new ResponseEntity<>(HttpStatus.NOT_IMPLEMENTED);
    }

    /** Declared on the interface, not overridden by the controller. */
    @RequestMapping(method = RequestMethod.DELETE, value = "/things/{thingId}", produces = {"application/json"})
    default @Valid ResponseEntity<Void> deleteThing(@Min(value = 0) @PathVariable("thingId") Integer thingId) {
        return new ResponseEntity<>(HttpStatus.NOT_IMPLEMENTED);
    }
}
