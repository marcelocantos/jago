// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/rt/kafka/slice"
)

// spring-kafka annotations and types the listener slice judges
// (docs/design/kafka.md section 5).
const (
	AnnSendTo       = "org/springframework/messaging/handler/annotation/SendTo"
	AnnPayload      = "org/springframework/messaging/handler/annotation/Payload"
	AnnRetryable    = "org/springframework/kafka/annotation/RetryableTopic"
	AnnEnableKafka  = "org/springframework/kafka/annotation/EnableKafka"
	kafkaOpPrefix   = "kafka "
	kafkaFramework  = "spring-kafka"
	kafkaRefusedFmt = "@KafkaListener(%s)"
)

// kafkaCustomisations are application beans that change what every listener
// container does. An application that defines one is outside the slice
// until the bean's effect is modelled.
var kafkaCustomisations = []string{
	"org/springframework/kafka/config/KafkaListenerContainerFactory",
	"org/springframework/kafka/core/ConsumerFactory",
	"org/springframework/kafka/listener/CommonErrorHandler",
	"org/springframework/kafka/listener/ConsumerAwareRebalanceListener",
	"org/springframework/kafka/listener/RecordInterceptor",
	"org/springframework/kafka/listener/ContainerCustomizer",
	"org/springframework/kafka/support/converter/RecordMessageConverter",
	"org/springframework/kafka/support/converter/MessageConverter",
	"org/springframework/kafka/annotation/KafkaListenerConfigurer",
	"org/springframework/boot/autoconfigure/kafka/DefaultKafkaConsumerFactoryCustomizer",
	"org/springframework/boot/kafka/autoconfigure/DefaultKafkaConsumerFactoryCustomizer",
	"org/springframework/boot/autoconfigure/kafka/ConcurrentKafkaListenerContainerFactoryConfigurer",
	"org/springframework/boot/kafka/autoconfigure/ConcurrentKafkaListenerContainerFactoryConfigurer",
	"org/springframework/kafka/listener/adapter/RecordFilterStrategy",
}

// KafkaRefusal is one reason a Kafka listener is outside the slice rt/kafka
// models. Where names the class and member it is found on.
type KafkaRefusal struct {
	Name         string
	Class        string
	Member       string
	CrossCutting bool
}

// IsKafkaOperation reports whether op is a spring-kafka listener.
func IsKafkaOperation(op Operation) bool {
	return op.Kind == "listener" && strings.HasPrefix(op.Name, kafkaOpPrefix)
}

// KafkaListenerRefusals lists everything about a Kafka listener operation
// that rt/kafka does not model, by name. Empty means the listener's own
// declaration, its parameters, the application's container customisations
// and (with a reference configuration) the spring.kafka keys are all
// inside the slice. It never guesses: a declaration it cannot read is a
// refusal too.
func (ix *Index) KafkaListenerRefusals(op Operation) []KafkaRefusal {
	if !IsKafkaOperation(op) {
		return nil
	}
	var out []KafkaRefusal
	refuse := func(class, member, format string, args ...any) {
		out = append(out, KafkaRefusal{Name: fmt.Sprintf(format, args...), Class: class, Member: member})
	}
	name, desc := op.Method, ""
	if i := strings.IndexByte(name, '('); i >= 0 {
		name, desc = name[:i], name[i:]
	}
	owner, m := ix.kafkaMethod(op.Class, name, desc)
	if m == nil {
		refuse(op.Class, op.Method, "listener method %s not found", op.Method)
		return out
	}
	anns := ix.MethodAnnotations(op.Class, m)
	listeners := ix.FindAll(anns, AnnKafkaListener)
	switch {
	case len(listeners) == 0:
		// A class-level @KafkaListener with @KafkaHandler methods
		// dispatches on the payload type.
		refuse(op.Class, op.Method, "class-level @KafkaListener with @KafkaHandler")
		return out
	case len(listeners) > 1:
		refuse(op.Class, op.Method, "several @KafkaListener annotations on one method")
		return out
	}
	l := listeners[0]
	var attrs []string
	for a := range l.Attrs {
		attrs = append(attrs, a)
	}
	sort.Strings(attrs)
	for _, a := range attrs {
		if contains(slice.Attributes, a) {
			continue
		}
		def, known := slice.Defaults[a]
		if !known {
			refuse(owner, op.Method, kafkaRefusedFmt, a)
			continue
		}
		v := l.Attrs[a]
		if a == "autoStartup" && (v == "true" || v == "") {
			continue
		}
		if !sameAttr(v, def) {
			refuse(owner, op.Method, kafkaRefusedFmt, a)
		}
	}
	if len(l.Attrs.Strings("topics")) == 0 {
		refuse(owner, op.Method, "@KafkaListener without topics (topicPattern or topicPartitions)")
	}
	for _, a := range []string{"id", "groupId", "topics"} {
		for _, v := range l.Attrs.Strings(a) {
			if strings.Contains(v, "#{") {
				refuse(owner, op.Method, "@KafkaListener(%s) SpEL expression %q", a, v)
			}
		}
	}
	if ix.Has(anns, AnnSendTo) || ix.Has(ix.ClassAnnotations(op.Class), AnnSendTo) {
		refuse(owner, op.Method, "@SendTo reply")
	}
	if ix.Has(anns, AnnRetryable) || ix.Has(ix.ClassAnnotations(op.Class), AnnRetryable) {
		refuse(owner, op.Method, "@RetryableTopic")
	}
	params, ret := classfile.SplitDescriptor(m.Descriptor)
	if ret != "V" {
		refuse(owner, op.Method, "listener return type %s (a reply)", ret)
	}
	if len(params) != 1 || params[0] != slice.StringParameter {
		refuse(owner, op.Method, "listener parameters (%s) (one String payload is modelled)", strings.Join(params, ""))
	} else if len(m.ParamAnnotations) > 0 {
		for _, pa := range m.ParamAnnotations[0] {
			if pa.TypeName() != AnnPayload || len(pa.Elements) != 0 {
				refuse(owner, op.Method, "parameter annotation @%s", dotted(pa.TypeName()))
			}
		}
	}
	out = append(out, ix.kafkaCustomisationRefusals()...)
	out = append(out, ix.kafkaConfigurationRefusals()...)
	return out
}

// kafkaMethod finds the listener method on class or a superclass.
func (ix *Index) kafkaMethod(class, name, desc string) (string, *classfile.Member) {
	for _, c := range append([]string{class}, ix.Supers(class)...) {
		e, ok := ix.App.Classes[c]
		if !ok {
			continue
		}
		for _, m := range e.Class.Methods {
			if m.Name == name && m.Descriptor == desc && m.Access&classfile.AccAbstract == 0 {
				return c, m
			}
		}
	}
	return "", nil
}

// kafkaCustomisationRefusals names application bean methods and
// components whose type changes every listener container.
func (ix *Index) kafkaCustomisationRefusals() []KafkaRefusal {
	var out []KafkaRefusal
	for _, name := range ix.App.AppClasses() {
		c := ix.App.Classes[name].Class
		if c.Access&(classfile.AccInterface|classfile.AccAnnotation) == 0 && ix.Has(ix.ClassAnnotations(name), "org/springframework/stereotype/Component") {
			for _, t := range kafkaCustomisations {
				if ix.IsA(name, t) {
					out = append(out, KafkaRefusal{Name: fmt.Sprintf("application component %s is a %s", dotted(name), dotted(t)), Class: name, CrossCutting: true})
				}
			}
		}
		for _, m := range c.Methods {
			if !ix.Has(m.Annotations, AnnBean) {
				continue
			}
			_, ret := classfile.SplitDescriptor(m.Descriptor)
			if len(ret) < 3 || ret[0] != 'L' {
				continue
			}
			rt := ret[1 : len(ret)-1]
			for _, t := range kafkaCustomisations {
				if ix.IsA(rt, t) {
					out = append(out, KafkaRefusal{Name: fmt.Sprintf("application bean %s.%s returns a %s", dotted(name), m.Name, dotted(t)), Class: name, Member: m.Name + m.Descriptor, CrossCutting: true})
					break
				}
			}
		}
	}
	return out
}

// kafkaConfigurationRefusals judges the spring.kafka keys a reference
// configuration sets. Without one the keys are constrained at startup by
// rt/kafka, which refuses the same set by name, so nothing is refused
// here.
func (ix *Index) kafkaConfigurationRefusals() []KafkaRefusal {
	if ix.Reference == nil {
		return nil
	}
	d, keys := ix.PropertyKeys("spring.kafka")
	if !d.Decided {
		return []KafkaRefusal{{Name: "spring.kafka (" + d.Why + ")", Class: referenceConfiguration, CrossCutting: true}}
	}
	var out []KafkaRefusal
	for _, k := range keys {
		rel := strings.TrimPrefix(k, "spring.kafka.")
		if !slice.ConsumerKey(rel) {
			continue
		}
		v := ix.Property(k)
		if ok, why := slice.Key(rel, v.Value); !ok {
			out = append(out, KafkaRefusal{Name: why, Class: referenceConfiguration, CrossCutting: true})
		}
	}
	return out
}

// KafkaRegistration attests that a Kafka listener is registered whatever
// the configuration: a method-level @KafkaListener on a component the
// supported scan registers, with no condition on it or its class. Topic
// and group placeholders do not stop it: the binary resolves them at
// startup as Spring does, so they change no code (principles.md section
// 3). A SpEL expression does not stop registration either; it is a
// blocker of its own (KafkaListenerRefusals).
func (a ScanAttestation) attestKafka(ix *Index, op Operation) RegistrationAttestation {
	if !IsKafkaOperation(op) || !a.Registers(ix.App, op.Class) ||
		ix.Has(ix.ClassAnnotations(op.Class), annConditional) {
		return RegistrationAttestation{}
	}
	c := ix.App.Classes[op.Class].Class
	for _, inner := range c.InnerClasses {
		if inner.Inner == c.Name && (inner.Outer == "" || inner.Access&classfile.AccStatic == 0) {
			return RegistrationAttestation{}
		}
	}
	name, desc := op.Method, ""
	if i := strings.IndexByte(name, '('); i >= 0 {
		name, desc = name[:i], name[i:]
	}
	if _, m := ix.kafkaMethod(op.Class, name, desc); m == nil || ix.Has(ix.MethodAnnotations(op.Class, m), annConditional) {
		return RegistrationAttestation{}
	}
	return RegistrationAttestation{app: ix.App, name: op.Name, class: op.Class, method: op.Method}
}

func sameAttr(v, def any) bool {
	if l, ok := v.([]any); ok && len(l) == 0 {
		if d, ok := def.([]any); ok && len(d) == 0 {
			return true
		}
	}
	return reflect.DeepEqual(v, def)
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func dotted(internal string) string { return strings.ReplaceAll(internal, "/", ".") }

// referenceConfiguration is where a refused key is found.
const referenceConfiguration = "the reference configuration"

// KafkaSpec is what the generator needs of a listener inside the slice:
// its container id, group and topics as the annotation writes them.
type KafkaSpec struct {
	ID         string
	ExplicitID bool
	IDIsGroup  bool
	GroupID    string
	Topics     []string
}

// KafkaListenerSpec reads a Kafka listener operation's annotation. n is
// the listener's place among the application's listeners without an id:
// Spring numbers their containers
// org.springframework.kafka.KafkaListenerEndpointContainer#<n> in
// registration order, which only names the consumer thread.
func (ix *Index) KafkaListenerSpec(op Operation, n int) (KafkaSpec, error) {
	if refusals := ix.KafkaListenerRefusals(op); len(refusals) > 0 {
		return KafkaSpec{}, fmt.Errorf("%s: outside rt/kafka's slice: %s", op.Name, refusals[0].Name)
	}
	name, desc := op.Method, ""
	if i := strings.IndexByte(name, '('); i >= 0 {
		name, desc = name[:i], name[i:]
	}
	_, m := ix.kafkaMethod(op.Class, name, desc)
	l := ix.Find(ix.MethodAnnotations(op.Class, m), AnnKafkaListener)
	spec := KafkaSpec{ID: l.Attrs.String("id"), GroupID: l.Attrs.String("groupId"), Topics: l.Attrs.Strings("topics"), IDIsGroup: true}
	if v, ok := l.Attrs["idIsGroup"].(bool); ok {
		spec.IDIsGroup = v
	}
	spec.ExplicitID = spec.ID != ""
	if !spec.ExplicitID {
		spec.ID = fmt.Sprintf("org.springframework.kafka.KafkaListenerEndpointContainer#%d", n)
	}
	return spec, nil
}
