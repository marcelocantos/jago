# Runtime packs: contract

Runtime packs are the Go packages under `rt/` that stand in for a
replaced framework. Generated Go imports them; the transpiler copies
`rt/` into each output so the result is one self-contained Go module.

Rules for every pack:

- Standard library plus the dependencies already in `go.mod`. A new
  dependency is a judgement call recorded in `docs/judgement-calls.md`.
- Packages under `rt/` import only the standard library, each other
  and those dependencies. Never `internal/` or `oracle/`.
- **Held to fixtures recorded from real Spring.** Each pack has
  fixture files under `rt/<pack>/testdata/fixtures/` that were written
  by running real Spring (through `jago witness` or a recorder the pack
  documents) on stated inputs. The pack's tests replay the same inputs
  through the Go code and compare. A fixture is never written or edited
  by hand; the recorder and the command that produced each file are
  committed next to it.
- What a pack does not implement fails loudly at startup or at the
  call, naming the feature. It never silently behaves differently.
- No functional options (see `~/.claude/go.md`); a struct pointer for
  arguments.
- Makers do not accept their own pack: a reviewer on a different model
  adds fixture cases of its own choosing and re-runs.

## rt/config

Reproduces Spring Boot's externalised configuration, so the files and
environment variables that configure the Java service configure the Go
binary unchanged.

```go
type Args struct {
    Dir       string            // working directory: ./application.* and ./config/ are read here
    Classpath fs.FS             // the application's packaged resources
    Environ   []string          // KEY=VALUE, as os.Environ returns
    Args      []string          // command-line arguments
    Defaults  map[string]string // SpringApplication default properties (lowest precedence)
}

func Load(args *Args) (*Environment, error)

func (e *Environment) Get(key string) (string, bool) // Environment.getProperty: placeholders resolved
func (e *Environment) ActiveProfiles() []string
func (e *Environment) AcceptsProfiles(expr string) bool // @Profile expressions: !, &, |, parentheses
func (e *Environment) Sources() []string              // property source names, highest precedence first
func (e *Environment) Keys() []string                 // every property name in enumerable sources, sorted
func (e *Environment) Sub(prefix string) map[string]string // relaxed binding of one prefix, canonical kebab-case keys
```

Must match Boot for: property-source precedence (command line,
`SPRING_APPLICATION_JSON`, OS environment with relaxed names, config
data files outside then inside the jar, profile-specific over general,
defaults); `.properties`, `.yml` and `.yaml` including multi-document
files and `spring.config.activate.on-profile`; `spring.profiles.active`,
`include` and `group`; `spring.config.location`,
`additional-location` and `name`; `${placeholder:default}`; the
difference between `getProperty` (exact names except for the
environment source) and binder-style relaxed lookup (`Sub`).

Anything else Boot supports (`spring.config.import`, `${random.*}`,
config trees, encrypted values) is an error naming the feature when a
configuration uses it.
