// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// EnvironmentRow is one pair of one service in the corpus-wide table.
type EnvironmentRow struct {
	Service string `json:"service"`
	EnvPair
}

// Spread is the median and range of a share across pairs, in percent
// of a service's operations.
type Spread struct {
	Median float64 `json:"median_percent"`
	Min    float64 `json:"min_percent"`
	Max    float64 `json:"max_percent"`
}

// EnvironmentReport is the corpus-wide answer to how often two
// environments of one service need different code.
type EnvironmentReport struct {
	// ServicesWithPairs is how many services list two or more reference
	// configurations; PairsMeasured and PairsNotMeasured count their
	// pairs.
	ServicesWithPairs int `json:"services_with_two_or_more_reference_configurations"`
	PairsMeasured     int `json:"pairs_measured"`
	PairsNotMeasured  int `json:"pairs_not_measured"`
	// PairsWithApplicationDifference counts the measured pairs in which
	// at least one bean the application defines is registered under one
	// configuration and not the other.
	PairsWithApplicationDifference int `json:"pairs_with_an_application_bean_that_differs"`
	// PairsWithDifference counts those in which any candidate differs.
	PairsWithDifference int `json:"pairs_with_a_candidate_that_differs"`
	// OperationsReachingDifferent is, across the measured pairs, the
	// share of the service's operations that reach a differently wired
	// candidate; the second is the same counting only candidates the
	// application defines, and the third those that reach a candidate
	// that cannot be decided.
	OperationsReachingDifferent            Spread `json:"operations_reaching_a_differently_wired_bean"`
	OperationsReachingDifferentApplication Spread `json:"operations_reaching_a_differently_wired_application_bean"`
	OperationsReachingUndecided            Spread `json:"operations_reaching_an_undecided_bean"`
	// Causes are the configuration keys and profile names whose
	// difference changes a candidate's outcome, by how many services
	// have a measured pair in which they do.
	Causes []Ranked         `json:"causes_by_services"`
	Pairs  []EnvironmentRow `json:"pairs"`
}

func percent(n, of int) float64 {
	if of == 0 {
		return 0
	}
	return math.Round(float64(n)*1000/float64(of)) / 10
}

func spread(values []float64) Spread {
	if len(values) == 0 {
		return Spread{}
	}
	v := append([]float64{}, values...)
	sort.Float64s(v)
	med := v[len(v)/2]
	if len(v)%2 == 0 {
		med = math.Round((v[len(v)/2-1]+v[len(v)/2])*5) / 10
	}
	return Spread{Median: med, Min: v[0], Max: v[len(v)-1]}
}

func aggregateEnvironments(r *Report) {
	e := &r.Environments
	*e = EnvironmentReport{Pairs: []EnvironmentRow{}}
	var shareAny, shareApp, shareUndec []float64
	causeServices := map[string]map[string]bool{}
	for _, s := range r.Services {
		if s.Environments == nil {
			continue
		}
		e.ServicesWithPairs++
		for _, p := range s.Environments.Pairs {
			e.Pairs = append(e.Pairs, EnvironmentRow{Service: s.Name, EnvPair: p})
			if p.NotMeasured != "" {
				e.PairsNotMeasured++
				continue
			}
			e.PairsMeasured++
			if p.Different.Application > 0 {
				e.PairsWithApplicationDifference++
			}
			if p.Different.Total() > 0 {
				e.PairsWithDifference++
			}
			shareAny = append(shareAny, percent(p.OperationsDifferent, p.Operations))
			shareApp = append(shareApp, percent(p.OperationsDifferentApplication, p.Operations))
			shareUndec = append(shareUndec, percent(p.OperationsUndecided, p.Operations))
			for k := range p.Causes {
				if causeServices[k] == nil {
					causeServices[k] = map[string]bool{}
				}
				causeServices[k][s.Name] = true
			}
		}
	}
	e.OperationsReachingDifferent = spread(shareAny)
	e.OperationsReachingDifferentApplication = spread(shareApp)
	e.OperationsReachingUndecided = spread(shareUndec)
	counts := map[string]int{}
	for k, svcs := range causeServices {
		counts[k] = len(svcs)
	}
	e.Causes = rank(counts)

	var sb strings.Builder
	if e.PairsMeasured == 0 {
		sb.WriteString("No pair of reference configurations could be measured.")
	} else {
		fmt.Fprintf(&sb, "Of the %d measured pairs of reference configurations (in %d of the %d services), at least one application-defined bean is registered under one configuration and not the other in %d of them, and the share of a service's operations that reach a differently wired bean is %.1f%% at the median and ranges from %.1f%% to %.1f%% across the pairs",
			e.PairsMeasured, measuredServices(e), r.Totals.Services, e.PairsWithApplicationDifference, e.OperationsReachingDifferent.Median, e.OperationsReachingDifferent.Min, e.OperationsReachingDifferent.Max)
		if e.PairsNotMeasured > 0 {
			fmt.Fprintf(&sb, " (%d further pairs could not be measured, and operations that reach a bean whose wiring cannot be decided statically are counted separately)", e.PairsNotMeasured)
		}
		sb.WriteString(".")
	}
	r.Verdict.EnvironmentsStatement = sb.String()
}

func measuredServices(e *EnvironmentReport) int {
	seen := map[string]bool{}
	for _, p := range e.Pairs {
		if p.NotMeasured == "" {
			seen[p.Service] = true
		}
	}
	return len(seen)
}

// environmentsMarkdown writes the Environments section.
func (r *Report) environmentsMarkdown(w func(format string, args ...any)) {
	e := &r.Environments
	w("\n## Environments\n\n")
	w("How often two environments of one service need different code. For each service that lists two or more reference configurations in the corpus, and for each pair of them, the census builds each configuration's property set with `rt/config` (the port of Spring Boot's configuration loading) from the application's own configuration files as packaged in the jar, evaluates every bean candidate under each with the guarded wiring `rt/wiring` uses (`EvaluateOpen`: the generator's evaluation, extended to guards that cannot be answered), and classifies the candidate. **Same**: registered under both or neither. **Different**: registered under one and not the other. **Undecided**: under at least one configuration a guard cannot be answered statically (a condition class with no Go implementation, a guard over beans that depends on another undecided candidate, a property that cannot be resolved); the census does not guess. An operation needs different code in two environments when a bean in its closure is wired differently; reaching a bean means the closure holds the class the candidate is declared as, or its bean method.\n\n")
	w("The profiles of a configuration come from the files the corpus lists for it: `application-<profile>.*` implies that profile, and `application.*` names none; the base application file always loads. If the configuration's own `spring.profiles.active`, `.include` and groups already activate the implied profiles, that is the Environment; otherwise they are set as `spring.profiles.active` on the command line, replacing what the base file selected, as on a real run. A configuration that lists no file, or a file that is not a packaged `application*` file under `src/main/resources`, cannot be built, and the pairs it is in are not measured. No environment variables and no command line beyond the profiles are supplied. The notes beside the configurations in the corpus are prose and are not read, so a profile that only a note or a boot command names (PetClinic REST's `jdbc`) is not active in the Environment built here.\n\n")
	w("Limits. Candidates are the static universe (`bean_candidates`): beans that definition-phase registrars add (Spring Data repositories, for one) are not in it, so a difference there is invisible, not absent. Reaching goes by the closure the census computes, which includes the code the framework applies around every operation: a bean method the framework alone consumes is in every operation's closure, so an operation can reach a differently wired bean only through that over-wide part. A bean that code reaches only through a framework type is not reached. Undecided candidates are not counted as different, so the differences are a floor on what separates two environments. The conditions that have Go implementations in the runtime packs are not used: they assume the generated binary's class path, not the jar's.\n\n")

	w("### Configurations read\n\n| Service | Configuration | Files | Profiles from file names | Active profiles | How |\n|---|---|---|---|---|---|\n")
	for _, s := range r.Services {
		if s.Environments == nil {
			continue
		}
		for _, c := range s.Environments.Configurations {
			how := c.Activation
			active := strings.Join(c.ActiveProfiles, ", ")
			if c.NotMeasured != "" {
				how = "not built: " + c.NotMeasured
			}
			w("| %s | %s | %s | %s | %s | %s |\n", s.Name, c.Name, mdList(c.Files), strings.Join(c.ProfilesFromFiles, ", "), active, how)
		}
	}

	w("\n### Pairs\n\n")
	w("%d pairs of %d services measured, %d not measured.\n\n", e.PairsMeasured, measuredServices(e), e.PairsNotMeasured)
	w("| Service | Pair | Candidates | Different (application / library) | Undecided (application / library) | Operations reaching a different bean (of which an application bean) | Operations reaching an undecided bean | Operations |\n|---|---|---|---|---|---|---|---|\n")
	for _, p := range e.Pairs {
		if p.NotMeasured != "" {
			continue
		}
		w("| %s | %s / %s | %d | %d / %d | %d / %d | %d (%d) | %d | %d |\n", p.Service, p.A, p.B, p.Candidates, p.Different.Application, p.Different.Library, p.Undecided.Application, p.Undecided.Library, p.OperationsDifferent, p.OperationsDifferentApplication, p.OperationsUndecided, p.Operations)
	}
	if e.PairsMeasured > 0 {
		w("\nAcross the measured pairs, the share of operations reaching a differently wired bean has median %.1f%% (range %.1f%% to %.1f%%); counting only application-defined beans, median %.1f%% (range %.1f%% to %.1f%%); the share reaching a bean that cannot be decided, median %.1f%% (range %.1f%% to %.1f%%). %d of the %d pairs have a differing candidate of any kind.\n",
			e.OperationsReachingDifferent.Median, e.OperationsReachingDifferent.Min, e.OperationsReachingDifferent.Max,
			e.OperationsReachingDifferentApplication.Median, e.OperationsReachingDifferentApplication.Min, e.OperationsReachingDifferentApplication.Max,
			e.OperationsReachingUndecided.Median, e.OperationsReachingUndecided.Min, e.OperationsReachingUndecided.Max,
			e.PairsWithDifference, e.PairsMeasured)
	}
	w("\nSame outcome, by pair (application / library):\n\n| Service | Pair | Same |\n|---|---|---|\n")
	for _, p := range e.Pairs {
		if p.NotMeasured == "" {
			w("| %s | %s / %s | %d / %d |\n", p.Service, p.A, p.B, p.Same.Application, p.Same.Library)
		}
	}

	var notMeasured []EnvironmentRow
	for _, p := range e.Pairs {
		if p.NotMeasured != "" {
			notMeasured = append(notMeasured, p)
		}
	}
	if len(notMeasured) > 0 {
		w("\nPairs not measured:\n\n")
		for _, p := range notMeasured {
			w("- %s, %s / %s: %s\n", p.Service, p.A, p.B, p.NotMeasured)
		}
	}

	w("\n### Candidates that differ\n\nEvery differing candidate the application defines, and what decides it. The libraries' are in `report.json`.\n\n| Service | Pair | Bean | Source | Registered under | Decided by | Operations reaching it |\n|---|---|---|---|---|---|---|\n")
	none := true
	for _, p := range e.Pairs {
		for _, d := range p.Differences {
			if !d.Application {
				continue
			}
			none = false
			why := strings.Join(d.Because, ", ")
			if why == "" {
				why = "a guard over beans"
			}
			w("| %s | %s / %s | `%s` | `%s` | %s | %s | %d |\n", p.Service, p.A, p.B, strings.ReplaceAll(d.Bean, "|", "\\|"), strings.ReplaceAll(d.Source, "/", "."), d.RegisteredIn, why, d.Operations)
		}
	}
	if none {
		w("| none | | | | | | |\n")
	}

	w("\n### Keys and profiles whose difference changes a candidate's outcome\n\n| Services | Key or profile |\n|---|---|\n")
	if len(e.Causes) == 0 {
		w("| none | |\n")
	}
	for i, c := range e.Causes {
		if i >= 40 {
			w("| | ... %d more |\n", len(e.Causes)-40)
			break
		}
		w("| %d | `%s` |\n", c.Count, c.Name)
	}
}

func mdList(items []string) string {
	if len(items) == 0 {
		return ""
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = "`" + it + "`"
	}
	return strings.Join(out, ", ")
}
