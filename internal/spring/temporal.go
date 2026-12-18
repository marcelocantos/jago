// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/internal/classfile"
)

const (
	temporalWorkflowImpl      = "io/temporal/spring/boot/WorkflowImpl"
	temporalActivityImpl      = "io/temporal/spring/boot/ActivityImpl"
	temporalWorkflowInterface = "io/temporal/workflow/WorkflowInterface"
	temporalActivityInterface = "io/temporal/activity/ActivityInterface"
	temporalWorkflowMethod    = "io/temporal/workflow/WorkflowMethod"
	temporalActivityMethod    = "io/temporal/activity/ActivityMethod"
)

// TemporalWorkflowInterfaceAnnotation is @WorkflowInterface,
// TemporalActivityInterfaceAnnotation @ActivityInterface, and
// TemporalWorkflowMethodAnnotation @WorkflowMethod.
const (
	TemporalWorkflowInterfaceAnnotation = temporalWorkflowInterface
	TemporalActivityInterfaceAnnotation = temporalActivityInterface
	TemporalWorkflowMethodAnnotation    = temporalWorkflowMethod
)

// Names of the facts a Temporal declaration depends on.
const (
	TemporalNamespace     = "namespace"
	TemporalTaskQueue     = "task queue"
	TemporalWorkerPackage = "worker package"
)

// TemporalFacts are what the bytecode and packaged properties decide
// about where a @WorkflowImpl or @ActivityImpl class is registered. A
// fact that is a placeholder, computed or absent is not decided: it is
// in Unresolved, with the reason, and its value is empty.
type TemporalFacts struct {
	Namespace  string   `json:"namespace,omitempty"`
	TaskQueues []string `json:"task_queues,omitempty"`
	Packages   []string `json:"worker_packages,omitempty"`
	// RegistersActivityBeans is set on an activity decided to be
	// registered: a Spring bean the scan owns, with activity bean
	// registration on.
	RegistersActivityBeans bool `json:"registers_activity_beans,omitempty"`
	// Unresolved lists the undecided facts in a fixed order.
	Unresolved []TemporalGap `json:"unresolved,omitempty"`
}

// TemporalGap names one fact the packaged inputs do not decide.
type TemporalGap struct {
	Fact   string `json:"fact"`
	Reason string `json:"reason"`
}

// temporalCandidates inventories the starter's annotation declarations.
// A worker's registration is not established by these declarations, so
// none issues a receipt. The namespace, task queue and worker package
// are decided when they are literal and left named when they are not.
func (ix *Index) temporalCandidates(scan ScanAttestation) []AssessedOperation {
	var out []AssessedOperation
	var settings temporalSettings
	var settled bool
	seen := map[[3]string]bool{}
	for name, entry := range ix.App.Classes {
		class := entry.Class
		if class.Access&(classfile.AccAbstract|classfile.AccInterface|classfile.AccEnum) != 0 {
			continue
		}
		workflow := hasDirectAnnotation(class, temporalWorkflowImpl)
		activity := hasDirectAnnotation(class, temporalActivityImpl)
		if !workflow && !activity {
			continue
		}
		if !settled {
			settings, settled = ix.temporalSettings(), true
		}
		facts := ix.temporalFacts(name, class, settings, scan)
		implementations := map[string]bool{}
		for _, method := range ix.declaredAndInherited(name) {
			if method.Access&classfile.AccPublic != 0 && method.Access&(classfile.AccAbstract|classfile.AccStatic) == 0 {
				implementations[method.Name+method.Descriptor] = true
			}
		}
		for _, contract := range ix.Supers(name) {
			entry := ix.App.Classes[contract]
			if entry == nil || entry.Class.Access&classfile.AccInterface == 0 {
				continue
			}
			iface := entry.Class
			activityType := ix.Find(iface.Annotations, temporalActivityInterface)
			for _, method := range iface.Methods {
				signature := method.Name + method.Descriptor
				if !implementations[signature] || method.Access&(classfile.AccStatic|classfile.AccPrivate|classfile.AccSynthetic) != 0 {
					continue
				}
				var kind, remoteName string
				switch {
				case workflow && hasDirectAnnotation(iface, temporalWorkflowInterface):
					ann := ix.Find(method.Annotations, temporalWorkflowMethod)
					if ann == nil {
						continue
					}
					kind, remoteName = "workflow", TemporalWorkflowType(ix, contract, method)
				case activity && activityType != nil:
					kind, remoteName = "activity", TemporalActivityType(ix, contract, method)
				default:
					continue
				}
				label := "temporal " + kind + " " + remoteName
				key := [3]string{label, name, signature}
				if !seen[key] {
					seen[key] = true
					op := Operation{Name: label, Kind: kind, Class: name, Method: signature, Temporal: facts}
					out = append(out, AssessedOperation{Operation: op, Registration: scan.attestActivity(ix, op)})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Operation, out[j].Operation
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		return a.Method < b.Method
	})
	return out
}

// TemporalOperations are the Temporal workflow and activity operations
// with the facts the class files decide alone: the task queues (a
// literal taskQueues value). jago build plans them beside Operations;
// whether the starter registers them under a configuration is checked
// at startup by the binary (rt/temporal.ActivityDiscovery).
func (ix *Index) TemporalOperations() []Operation {
	var out []Operation
	for _, a := range ix.temporalCandidates(ScanAttestation{}) {
		out = append(out, a.Operation)
	}
	return out
}

// attestActivity attests the starter's registration of an activity
// (🎯T40) or a workflow (🎯T39): its namespace and task queues decided,
// and, for an activity, registered as a Spring bean the scan owns,
// unconditionally; for a workflow, under a decided workflow package
// with no condition the starter's class path scan would evaluate.
// Whether its queue moves to Go whole is the report's to decide, across
// operations.
func (a ScanAttestation) attestActivity(ix *Index, op Operation) RegistrationAttestation {
	f := op.Temporal
	if f == nil || len(f.Unresolved) != 0 || len(f.TaskQueues) == 0 || f.Namespace == "" ||
		ix.Has(ix.ClassAnnotations(op.Class), annConditional) {
		return RegistrationAttestation{}
	}
	switch op.Kind {
	case "activity":
		if !f.RegistersActivityBeans || !a.Registers(ix.App, op.Class) || ix.ClassCondition(op.Class).Outcome != ConditionActive {
			return RegistrationAttestation{}
		}
	case "workflow":
		if len(f.Packages) == 0 {
			return RegistrationAttestation{}
		}
	default:
		return RegistrationAttestation{}
	}
	return RegistrationAttestation{app: ix.App, name: op.Name, class: op.Class, method: op.Method}
}

// Temporal starter 1.38 property names (WorkersAutoDiscoveryProperties).
const (
	temporalNamespaceProp = "spring.temporal.namespace"
	temporalDiscovery     = "spring.temporal.workers-auto-discovery."
)

// temporalSettings is what the reference configuration decides for the
// whole application about worker auto-discovery, or why it does not.
type temporalSettings struct {
	namespace, namespaceWhy string
	// workflowPackages is the effective list: packages and
	// workflow-packages. packagesWhy says why it is not decided.
	workflowPackages []string
	packagesWhy      string
	// activityBeans is the starter's isRegisterActivityBeans switch.
	activityBeans    bool
	activityBeansWhy string
}

func (ix *Index) temporalSettings() temporalSettings {
	var cfg temporalSettings

	ns := ix.Property(temporalNamespaceProp)
	switch {
	case !ns.Decided:
		cfg.namespaceWhy = ns.Why
	case !ns.Set || ns.Value == "":
		cfg.namespaceWhy = temporalNamespaceProp + " is not set in the reference configuration"
	default:
		cfg.namespace = ns.Value
	}

	// The properties object refuses packages beside any of these, so a
	// boot with both would not start: nothing is decided from it.
	d, packages := ix.PropertyList(temporalDiscovery + "packages")
	wd, workflowPackages := ix.PropertyList(temporalDiscovery + "workflow-packages")
	var siblings []PropertyDecision
	for _, name := range []string{"enabled", "register-activity-beans", "register-nexus-service-beans"} {
		siblings = append(siblings, ix.Property(temporalDiscovery+name))
	}
	switch {
	case !d.Decided:
		cfg.packagesWhy, cfg.activityBeansWhy = d.Why, d.Why
	case !wd.Decided:
		cfg.packagesWhy, cfg.activityBeansWhy = wd.Why, wd.Why
	default:
		for _, s := range siblings {
			if !s.Decided {
				cfg.packagesWhy, cfg.activityBeansWhy = s.Why, s.Why
			}
		}
	}
	if cfg.packagesWhy != "" {
		return cfg
	}
	enabled, registerActivities, registerNexus := siblings[0], siblings[1], siblings[2]
	if len(packages) != 0 && (enabled.Set || wd.Set || registerActivities.Set || registerNexus.Set) {
		why := temporalDiscovery + "packages is set beside enabled, workflow-packages, register-activity-beans or register-nexus-service-beans, which the starter refuses"
		cfg.packagesWhy, cfg.activityBeansWhy = why, why
		return cfg
	}
	cfg.workflowPackages = append(append([]string{}, packages...), workflowPackages...)
	if len(cfg.workflowPackages) == 0 {
		cfg.packagesWhy = "no workflow package is set in the reference configuration (packages, workflow-packages)"
	}
	// isRegisterActivityBeans: the explicit switch, else enabled=true
	// or any deprecated packages entry.
	switch {
	case registerActivities.Set:
		cfg.activityBeans = strings.EqualFold(strings.TrimSpace(registerActivities.Value), "true")
	default:
		cfg.activityBeans = strings.EqualFold(strings.TrimSpace(enabled.Value), "true") && enabled.Set || len(packages) != 0
	}
	if !cfg.activityBeans {
		cfg.activityBeansWhy = "activity bean registration is off: none of register-activity-beans, enabled or packages turns it on"
	}
	return cfg
}

// temporalFacts decides the task queue from the class's own annotations
// and the namespace and registration from the reference configuration.
// A workflow is registered when its class is under an effective
// workflow package; an activity when it is a Spring bean the scan owns
// and activity bean registration is on, whatever its package.
func (ix *Index) temporalFacts(name string, class *classfile.Class, cfg temporalSettings, scan ScanAttestation) *TemporalFacts {
	facts := &TemporalFacts{}
	gaps := map[string]string{}
	workflow := hasDirectAnnotation(class, temporalWorkflowImpl)
	activity := hasDirectAnnotation(class, temporalActivityImpl)

	var queues []string
	var named bool
	for _, typ := range []string{temporalWorkflowImpl, temporalActivityImpl} {
		if !hasDirectAnnotation(class, typ) {
			continue
		}
		if ann := ix.Find(class.Annotations, typ); ann != nil {
			queues = append(queues, ann.Attrs.Strings("taskQueues")...)
			named = named || len(ann.Attrs.Strings("workers")) != 0
		}
	}
	// The queue is a constant in the class file, so no property can
	// replace it. A placeholder is resolved against the environment.
	switch {
	case named:
		gaps[TemporalTaskQueue] = "registered through named workers, whose queues are configuration"
	case len(queues) == 0:
		gaps[TemporalTaskQueue] = "no taskQueues value, so it is not registered by task queue"
	default:
		for _, q := range queues {
			if q == "" || strings.Contains(q, "${") || strings.Contains(q, "#{") {
				gaps[TemporalTaskQueue] = fmt.Sprintf("taskQueues value %q is empty or a placeholder", q)
				break
			}
		}
		if gaps[TemporalTaskQueue] == "" {
			facts.TaskQueues = queues
		}
	}

	if cfg.namespaceWhy != "" {
		gaps[TemporalNamespace] = cfg.namespaceWhy
	} else {
		facts.Namespace = cfg.namespace
	}

	pkg := strings.ReplaceAll(path.Dir(class.Name), "/", ".")
	switch {
	case workflow && cfg.packagesWhy != "":
		gaps[TemporalWorkerPackage] = cfg.packagesWhy
	case workflow && !coveredByPackage(pkg, cfg.workflowPackages):
		gaps[TemporalWorkerPackage] = fmt.Sprintf("%s is not under the workflow packages %s", pkg, strings.Join(cfg.workflowPackages, ", "))
	case activity && cfg.activityBeansWhy != "":
		gaps[TemporalWorkerPackage] = cfg.activityBeansWhy
	case activity && !(scan.Registers(ix.App, name) && !ix.Has(ix.ClassAnnotations(name), annConditional)):
		gaps[TemporalWorkerPackage] = "not an unconditional Spring bean the component scan owns, and only beans are auto-registered as activities"
	}
	if gaps[TemporalWorkerPackage] == "" {
		if workflow {
			facts.Packages = cfg.workflowPackages
		}
		facts.RegistersActivityBeans = activity && !workflow
	}

	for _, fact := range []string{TemporalNamespace, TemporalTaskQueue, TemporalWorkerPackage} {
		if why := gaps[fact]; why != "" {
			facts.Unresolved = append(facts.Unresolved, TemporalGap{Fact: fact, Reason: why})
		}
	}
	return facts
}

func coveredByPackage(pkg string, roots []string) bool {
	for _, root := range roots {
		if pkg == root || strings.HasPrefix(pkg, root+".") {
			return true
		}
	}
	return false
}

// TemporalActivityType is the activity type name of an @ActivityInterface
// method: @ActivityMethod(name), else the interface's namePrefix and the
// method's name with its first letter capitalised.
func TemporalActivityType(ix *Index, iface string, method *classfile.Member) string {
	if ann := ix.Find(method.Annotations, temporalActivityMethod); ann != nil {
		if name := ann.Attrs.String("name"); name != "" {
			return name
		}
	}
	prefix := ""
	if e := ix.App.Classes[iface]; e != nil {
		if ann := ix.Find(e.Class.Annotations, temporalActivityInterface); ann != nil {
			prefix = ann.Attrs.String("namePrefix")
		}
	}
	letters := []rune(method.Name)
	letters[0] = unicode.ToUpper(letters[0])
	return prefix + string(letters)
}

// Temporal stub factories: each returns a proxy of the interface its
// first argument names, whose calls go to the Temporal server.
var temporalStubFactories = map[string]string{
	"io/temporal/client/WorkflowClient.newWorkflowStub":  temporalWorkflowInterface,
	"io/temporal/workflow/Workflow.newChildWorkflowStub": temporalWorkflowInterface,
	"io/temporal/workflow/Workflow.newActivityStub":      temporalActivityInterface,
	"io/temporal/workflow/Workflow.newLocalActivityStub": temporalActivityInterface,
}

// TemporalStubInterface returns the application interface a Temporal
// stub factory call builds a stub of (its Class argument), or "" when the
// call is not such a factory or the class is not a constant.
func TemporalStubInterface(call *classfile.CallResult) string {
	if call == nil || temporalStubFactories[call.Member.Owner+"."+call.Member.Name] == "" ||
		!strings.HasPrefix(call.Member.Descriptor, "(Ljava/lang/Class;") || len(call.Args) == 0 {
		return ""
	}
	k, ok := call.Args[0].(classfile.ClassConst)
	if !ok {
		return ""
	}
	return k.Name
}

// TemporalStubAnnotation is the annotation the stub's interface must
// carry for the factory call to build a stub of it.
func TemporalStubAnnotation(call *classfile.CallResult) string {
	return temporalStubFactories[call.Member.Owner+"."+call.Member.Name]
}
