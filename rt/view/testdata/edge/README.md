# Edge-case view fixtures

`classpath/` holds templates and bundles written for the corners of
rt/view's subset. They are not PetClinic's. `recorded/` holds what the
real Thymeleaf 3.1.7 and SpEL wrote for them on 19 December 2026,
inside PetClinic's jar (Boot 4.2.0, Temurin 21, default locale en_AU),
with these templates and messages put in place of the application's and
`include-message=always`:

    ../record.sh <spring-petclinic.jar> edge recorded

`owner.<id>.first` is `owners/ownerDetails.html` at `/owners/<id>`,
added later the same day with the same jar (the other recordings are
unchanged); the test renders it from the model that
`../petclinic/views` recorded for that request.

`page.en.next` is `error.html`, rendered for a missing path as Boot's
error view (status 404, error "Not Found", path and message).
`welcome.<locale>.<state>` is `welcome.html` at `/`.

Recording showed two things worth knowing. Thymeleaf does not parse
`'a' + null` outside `${...}`, so the subset refuses it. And the JDK's
bundle cache answers `zh_TW` differently once it has served
`zh_TW_#Hant` in the same process; the recording asks for `zh_TW`
first, which gives Java's documented order.

These files are frozen. A change is its own commit with the reason.
