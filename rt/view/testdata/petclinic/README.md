# PetClinic view fixtures

`classpath/templates` and `classpath/messages` are copied unchanged
from spring-projects/spring-petclinic at
1a87d2987d2cb7bd4247859db286b068cad1c40c (Apache License 2.0), the
corpus revision.

`recorded/` holds responses of that revision's jar
(`spring-petclinic-4.0.0-SNAPSHOT.jar`: Boot 4.2.0, Thymeleaf 3.1.7)
run on Temurin 21 with its default H2 database, on 19 December 2026,
on a machine whose default locale is en_AU. Each `.html` is a response
body as sent; each `.hdr` is that response's headers with line ends
changed from CRLF to LF and nothing else.

Names are `<page>.<locale>.<state>`:

- page: `welcome` (`GET /`), `oups` (`GET /oups`, status 500),
  `notfound` (`GET /nosuch`, status 404);
- locale: the `lang` request parameter, or `none`;
- state: `first` is a request with no cookie; with `lang` it carried
  `?lang=<locale>`, which creates a session, so its links carry
  `;jsessionid=`. `next` is a request for the same page with that
  session's cookie and no parameter.

There are 23 cases of each page: `none.first`, and `first` and
`next` for de, en, es, fa, hi, ja, ko, pt, ru, tr and xx (a language
with no bundle).

Every request sent `Accept: text/html`. To record again: start the
jar with `--server.port=<port>`, and for each locale request
`/?lang=L` with a new cookie jar, then `/` and `/oups` with that jar,
then `/oups?lang=L` with a new jar. The translated `notfound` pages
(19 December 2026, the same jar, the JVM's default locale set to
en_AU) are recorded by [../record.sh](../record.sh):
`record.sh <jar> notfound <dir>`.

## views/

`views/<locale>/<step>` holds, for each step of `cases.json` in en, de
and fa, the response (`.hdr`, `.html`; a redirect has no body) and,
where a view rendered it, `.json`: the view's name, the locale, whether
the session was new, the model the view was handed (path variables
included) and the binding errors. `views/events.json` is every template
as Thymeleaf's parser read it. Recorded on 19 December 2026 from the
same jar, one session per locale, the steps in order (they create and
change owners, pets and visits, so the order is part of the data):

    go run ./internal/witness/recordviews -jar <jar> \
        -cases rt/view/testdata/petclinic/cases.json \
        -out rt/view/testdata/petclinic/views

The recorder is an interceptor added to the application's class path
(`internal/witness/views`); the application is unchanged.

These files are frozen. A change is its own commit with the reason.
