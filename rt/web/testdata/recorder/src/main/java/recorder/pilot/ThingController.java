// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package recorder.pilot;

import java.net.URI;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.atomic.AtomicInteger;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.http.HttpHeaders;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.CrossOrigin;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.servlet.support.ServletUriComponentsBuilder;

/** The pilot service's controller shape: every mapping comes from the interface. */
@RestController
@CrossOrigin(exposedHeaders = "errors, content-type")
@RequestMapping("/api")
public class ThingController implements ThingsApi {
    private final AtomicInteger ids = new AtomicInteger(10);

    static URI location(String collection, Integer id) {
        String path = ServletUriComponentsBuilder.fromCurrentContextPath()
                .path("/api/{collection}/{id}").buildAndExpand(collection, id).getPath();
        return URI.create(path);
    }

    static ThingDto sample(int id, String lastName) {
        ThingDto t = new ThingDto("George", lastName, "110 W. Liberty St.", "Madison", "6085551023", new ArrayList<>());
        t.setId(id);
        PartDto p = new PartDto();
        p.setId(1);
        p.setName("Leo");
        p.setBirthDate(LocalDate.of(2010, 9, 7));
        p.setThingId(id);
        t.getParts().add(p);
        return t;
    }

    @Override
    public ResponseEntity<List<ThingDto>> listThings(String lastName) {
        List<ThingDto> things = new ArrayList<>();
        if (lastName == null) {
            things.add(sample(1, "Franklin"));
            things.add(sample(2, "Davis"));
        } else if (lastName.equals("Franklin")) {
            things.add(sample(1, "Franklin"));
        }
        if (things.isEmpty()) {
            return new ResponseEntity<>(HttpStatus.NOT_FOUND);
        }
        return new ResponseEntity<>(things, HttpStatus.OK);
    }

    @Override
    public ResponseEntity<ThingDto> getThing(Integer thingId) {
        if (thingId > 100) {
            return new ResponseEntity<>(HttpStatus.NOT_FOUND);
        }
        return new ResponseEntity<>(sample(thingId, "Franklin"), HttpStatus.OK);
    }

    @Override
    public ResponseEntity<ThingDto> addThing(ThingFieldsDto fields) {
        HttpHeaders headers = new HttpHeaders();
        ThingDto t = new ThingDto(fields.getFirstName(), fields.getLastName(), fields.getAddress(), fields.getCity(),
                fields.getTelephone(), new ArrayList<>());
        t.setId(ids.incrementAndGet());
        headers.setLocation(location("things", t.getId()));
        return new ResponseEntity<>(t, headers, HttpStatus.CREATED);
    }

    @Override
    public ResponseEntity<NoteDto> addNote(Integer thingId, Integer partId, NoteFieldsDto fields) {
        if (partId >= 900) {
            // What the JDBC layer raises for a row that violates a foreign key.
            throw new DataIntegrityViolationException("PreparedStatementCallback; SQL [insert into notes (part_id) values (?)]; "
                    + "insert or update on table \"notes\" violates foreign key constraint \"fk_notes_parts\"");
        }
        HttpHeaders headers = new HttpHeaders();
        NoteDto n = new NoteDto();
        n.setId(ids.incrementAndGet());
        n.setPartId(partId);
        n.setDate(fields.getDate());
        n.setDescription(fields.getDescription());
        headers.setLocation(location("notes", n.getId()));
        return new ResponseEntity<>(n, headers, HttpStatus.CREATED);
    }

    @Override
    public ResponseEntity<PartDto> addPart(Integer thingId, PartDto part) {
        HttpHeaders headers = new HttpHeaders();
        part.setId(ids.incrementAndGet());
        part.setThingId(thingId);
        headers.setLocation(location("parts", part.getId()));
        return new ResponseEntity<>(part, headers, HttpStatus.CREATED);
    }
}
