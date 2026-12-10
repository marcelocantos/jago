# Round 2 adversarial cases, decided before any of them were run

Commit under review: `eb6bce8d`. Nothing in this list was taken from the maker's request files or from round 1's `docs/reviews/rt-web/requests/`. Each id is one shape. HTTP ids are sent on Boot 3.5.16 and Boot 4.0.2 unless a line is named. JSON ids are round-tripped through Spring's Jackson converter on both lines.

Property sample rule (not a hand pick): sort the line's bindable names from `testdata/configmeta`. With `n` names, property `k` (0..59) is the name at index `floor(k*(n-1)/59)`, skipping ahead to the next unused index if rounding collides. Harmless probes are the same rule over the harmless subset, 15 names (`floor(k*(n-1)/14)`). Honoured recordings are the same rule over the honoured subset, 15 names.

## Registration and extension points

| Id | Shape |
|---|---|
| R01 | `@RestController` method returns `ModelAndView` |
| R02 | method returns `View` (`RedirectView`) |
| R03 | `void` method, no `@ResponseStatus`, no response parameter |
| R04 | `void` method with `HttpServletResponse`, writes status 204 and a header |
| R05 | `void` method with `@ResponseStatus(201)` |
| R06 | `ResponseEntity<Void>` with status 204 and a header |
| R07 | `ResponseEntity<String>` status 201, body, custom header |
| R08 | `HttpEntity<String>` (not `ResponseEntity`) |
| R09 | returns `Callable<String>` |
| R10 | returns `DeferredResult<String>` |
| R11 | returns `CompletableFuture<String>` |
| R12 | returns `ResponseBodyEmitter` |
| R13 | returns `SseEmitter` |
| R14 | returns `StreamingResponseBody` |
| R15 | returns `org.springframework.core.io.Resource` |
| R16 | returns `byte[]` `{0x00, 0xFF, 0x7F}` |
| R17 | returns `Optional<String>` present and empty |
| R18 | returns `Map<String,String>` insertion order `b` then `a` |
| R19 | `@ModelAttribute` method adding a value, plus a handler that reads it |
| R20 | `@InitBinder` that rejects the value `nope` |
| R21 | parameter `Principal` |
| R22 | parameter `Locale` |
| R23 | parameter `TimeZone` |
| R24 | parameter `InputStream` of the body |
| R25 | parameter `Reader` of the body |
| R26 | `@RequestPart` |
| R27 | `MultipartFile` |
| R28 | `@MatrixVariable` |
| R29 | `@CookieValue` required, missing, and with default |
| R30 | `@SessionAttribute` |
| R31 | `@RequestAttribute` |
| R32 | `@Valid` body followed by `BindingResult` |
| R33 | parameter `UriComponentsBuilder`, path appended |
| R34 | parameter `HttpMethod` |
| R35 | parameter `WebRequest` |
| R36 | parameter `HttpServletRequest` (remote addr, method) |
| R37 | a `HandlerInterceptor` bean that adds a header |
| R38 | a `ResponseBodyAdvice` that wraps the body |
| R39 | a `RequestBodyAdvice` that rejects an empty body |
| R40 | a custom `HttpMessageConverter` for `text/csv` |
| R41 | a custom `HandlerMethodArgumentResolver` |
| R42 | `WebMvcConfigurer.addCorsMappings` for `/r2/cors/**` |
| R43 | a `Filter` bean that adds `X-Filter: on` |
| R44 | `@CrossOrigin(origins="https://app.test")` simple and preflight |
| R45 | `@CrossOrigin(originPatterns="https://*.test")` |
| R46 | exception class `@ResponseStatus(418)` |
| R47 | handler `@ResponseStatus(202)` returning a body |
| R48 | `ResponseStatusException(409, "taken")` |
| R49 | throw an `ErrorResponse` implementation |
| R50 | two `@ControllerAdvice` beans, `@Order(5)` and `@Order(50)`, same exception |
| R51 | advice `basePackages` that does not include the controller |
| R52 | advice `assignableTypes` matching one controller |
| R53 | advice `annotations` matching `@RestController` only |
| R54 | advice method returns `String` without `@ResponseBody` |

## Content negotiation, binding, validation

| Id | Shape |
|---|---|
| N01 | `Accept: application/json;q=0.1, text/plain;q=0.9` on a String body |
| N02 | `Accept: */*` |
| N03 | `Accept: application/*` |
| N04 | `Accept: image/png` against a JSON-only handler |
| N05 | handler `produces=application/json`, `Accept: text/plain` (406) |
| N06 | handler `consumes=application/json`, `Content-Type: text/plain` (415) |
| N07 | String body, `Accept: text/plain` |
| N08 | String body, `Accept: application/json` |
| N09 | String body, `Accept: text/html` |
| N10 | request `Content-Type: text/plain;charset=ISO-8859-1` with a `é` byte |
| N11 | `Accept: text/plain;charset=ISO-8859-1` |
| N12 | `HEAD` on a handler that returns a body |
| N13 | `OPTIONS` and the `Allow` header, including an unmapped path |
| N14 | trailing slash on a mapped path and on an unmapped path |
| N15 | path `/{name}` with `file.txt` and `file.tar.gz` |
| N16 | path `/{name:[a-z]+}` and `/{id:\\d+}` |
| N17 | `%20`, `%2F`, over-encoded `%252F` |
| N18 | `@RequestParam(required=false) String` missing and empty |
| N19 | `@RequestParam(defaultValue="d")` missing and blank |
| N20 | `Optional<Integer>` missing, empty, and `0` |
| N21 | header `required=false`, `defaultValue`, missing |
| N22 | conversion failure for int, boolean, UUID, BigDecimal, float |
| N23 | `List<String>` from repeated parameters |
| N24 | `List<String>` from one comma-separated parameter |
| N25 | enum lower-case, exact, unknown |
| N26 | `@DateTimeFormat(pattern)` and `@DateTimeFormat(iso=DATE)` |
| N27 | `LocalDate` parameter with no `@DateTimeFormat` |
| N28 | `@Valid` body, two fields, message text and field order |
| N29 | `@Valid` on a request parameter |
| N30 | `@Valid` nested list element, constraint message |

## Container

| Id | Shape |
|---|---|
| C01 | one header whose request head is just under 8192 bytes |
| C02 | the same head just over 8192 |
| C03 | many 100-byte headers crossing the limit |
| C04 | two equal `Content-Length` headers |
| C05 | two disagreeing `Content-Length` headers |
| C06 | `Transfer-Encoding: chunked` |
| C07 | `Transfer-Encoding: gzip` and `chunked, chunked` |
| C08 | `Expect: 100-continue` with a body |
| C09 | two pipelined requests on one connection |
| C10 | keep-alive then `Connection: close` |
| C11 | form body just over 2MB when the limit is left at the default |
| C12 | `%` not followed by hex, in the path and in the query |
| C13 | `HTTP/1.0` request with no Host |
| C14 | absolute-form request target |
| C15 | raw backslash and raw NUL in the target |

## Proxy (raw echo upstream, raw client)

| Id | Shape |
|---|---|
| P01 | header order, case, and duplicates, including hop-by-hop |
| P02 | `Host` different from the upstream address |
| P03 | `X-Forwarded-For`, `X-Forwarded-Proto`, `X-Forwarded-Host` sent by the client, and the same request with none of them |
| P04 | chunked request with two trailers |
| P05 | chunked response with trailers |
| P06 | `Expect: 100-continue` where the upstream answers 100, and where it answers 417 |
| P07 | upgrade to WebSocket and bytes both ways, then a second message |
| P08 | response with no `Content-Length`, closed by the upstream |
| P09 | upstream that writes headers and then stalls |
| P10 | upstream that resets after half the body |
| P11 | 8MB body each direction, whether the proxy buffers |
| P12 | `HEAD` |
| P13 | status 102, 103, 204, 304, 299 with a reason phrase |
| P14 | HTTP/1.0 response from the upstream |
| P15 | absolute-form target forwarded or rewritten |

## JSON

| Id | Shape |
|---|---|
| J01 | bean `{}` with field initialisers, written back |
| J02 | same bean, one field null, initialiser of another kept |
| J03 | constructor computes a field the input does not name |
| J04 | constructor throws on an empty name |
| J05 | record, canonical constructor normalises |
| J06 | record compact constructor throws |
| J07 | `@JsonCreator` properties mode |
| J08 | `@JsonCreator` delegating mode |
| J09 | `@JsonProperty(access=READ_ONLY)` and `WRITE_ONLY` |
| J10 | `@JsonInclude` NON_NULL, NON_EMPTY, NON_DEFAULT, ALWAYS |
| J11 | `@JsonFormat` on a date, a number, and an enum |
| J12 | `@JsonValue` on an enum |
| J13 | `@JsonUnwrapped` |
| J14 | `@JsonAlias` on read |
| J15 | `@JsonIgnoreProperties` on read and write |
| J16 | `@JsonNaming(SnakeCaseStrategy)` |
| J17 | `@JsonSerialize` / `@JsonDeserialize` naming a custom class |
| J18 | `@JsonTypeInfo` property inclusion |
| J19 | `List<Map<String, List<Dto>>>` |
| J20 | `Optional<String>` and `OptionalInt` |
| J21 | `BigDecimal` `0.00`, `1E+2`, and a 40-digit integer |
| J22 | `BigInteger` past 2^64 |
| J23 | `float` and `double` text: `0.1`, `-0.0`, `1.0`, `1e20` |
| J24 | `long` `9007199254740993` |
| J25 | `char` one BMP, empty string, two chars, a non-BMP |
| J26 | `byte[]` of three bytes |
| J27 | `UUID` canonical and without hyphens |
| J28 | `LocalDate`, `LocalTime`, `LocalDateTime`, `Instant`, `OffsetDateTime`, `ZonedDateTime`, `Duration` |
| J29 | `Map` with string keys, insertion order, and an enum key |
| J30 | `null` for a primitive, a wrapper, and a `List` |
| J31 | unknown property |
| J32 | duplicate keys |
| J33 | nesting deeper than the line's limit, and one under it |
| J34 | a string longer than the default stream read constraint, if one is claimed |
| J35 | UTF-16 LE input with a BOM |
| J36 | truncated object, trailing comma, single quotes |
| J37 | self-reference |
| J38 | two-object cycle |
| J39 | two fields sharing one object (no identity annotation) |
| J40 | map that contains itself |
| J41 | `@JsonIgnore` on a field that has an initialiser |
| J42 | getter that throws |
| J43 | `Optional` field inside a bean |
| J44 | scientific `double` that is an integer (`1.0`) |
| J45 | Jackson 2 vs 3: the same `J36` inputs, messages compared across lines |
