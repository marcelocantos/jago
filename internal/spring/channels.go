// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/packs"
)

const (
	springFactories    = "META-INF/spring.factories"
	springComponents   = "META-INF/spring.components"
	springImports      = "META-INF/spring/"
	springApplication  = "org/springframework/boot/SpringApplication"
	classLoaderFactory = "java/lang/ClassLoader"
	webMVCConfigurer   = "org/springframework/web/servlet/config/annotation/WebMvcConfigurer"
	servletContextPath = "server.servlet.context-path"
)

// ControllerCallback names hooks invoked by MVC outside the handler's
// bytecode. Closure attests their bodies when the controller can run them.
func ControllerCallback(ix *Index, anns []*classfile.Annotation) bool {
	for _, name := range controllerCallbacks {
		if ix.Has(anns, name) {
			return true
		}
	}
	return false
}

var controllerCallbacks = []string{
	"org/springframework/web/bind/annotation/InitBinder",
	"org/springframework/web/bind/annotation/ModelAttribute",
	AnnExceptionHandle,
}

type ChannelAttestation struct {
	app         *appjar.App
	external    []string
	contextPath string
}

func (a ChannelAttestation) ExternalConfiguration() []string { return a.external }

func (a ChannelAttestation) Covers(app *appjar.App) bool { return app != nil && a.app == app }

func (a ChannelAttestation) OperationName(op Operation) string {
	if a.contextPath != "" && op.Kind == "http" {
		return op.HTTPMethod + " " + a.contextPath + op.Path
	}
	return op.Name
}

type DynamicRegistration struct {
	Class, Name, Reason string
}

type registrationChannels struct {
	ix          *Index
	cat         *packs.Catalog
	start       string
	scan        ScanAttestation
	launcher    string
	dynamic     []DynamicRegistration
	external    []string
	contextPath string
	// errorMapped is, by class, mapsErrorPath when the class maps the
	// error path, or why a mapping of it could not be resolved.
	errorMapped map[string]string
	// factoriesRead caches factoriesAutoConfigurationRead.
	factoriesRead *bool
	// telemetryDecided and telemetryWhy are telemetryModeled's: the
	// OpenTelemetry settings are judged once per run, and each reason the
	// provider was refused is named in place of it.
	telemetryDecided bool
	telemetryWhy     []string
}

// AssessChannels applies the closed registration rule: every channel
// that can change the application's handlers must be modeled or refused.
// The registration inventory is explicit. An unsupported channel is a
// failed check and cannot issue coverage for the archive.
func (ix *Index) AssessChannels(start string, scan ScanAttestation, cat *packs.Catalog) (ChannelAttestation, []string, []DynamicRegistration) {
	manifest := appjar.MainAttributes(ix.App.Resources["META-INF/MANIFEST.MF"])
	check := registrationChannels{
		ix: ix, cat: cat, start: start, scan: scan,
		launcher: appjar.ManifestAttribute(manifest, "Main-Class"),
	}
	channels := []func() []string{
		check.launchSource,      // Main-Class is checked when selecting Start-Class.
		check.classpathMetadata, // Import candidates, factories, indexes, service providers.
		check.routingProperties, // Packaged config changes the route prefix or registration.
		check.beanRegistrations, // Factory products, component types and programmatic mappings.
	}
	var gaps []string
	for _, channel := range channels {
		gaps = append(gaps, channel()...)
	}
	sort.Strings(gaps)
	sort.Slice(check.dynamic, func(i, j int) bool {
		a, b := check.dynamic[i], check.dynamic[j]
		if a.Class != b.Class {
			return a.Class < b.Class
		}
		return a.Name < b.Name
	})
	if len(gaps) != 0 {
		return ChannelAttestation{}, slices.Compact(gaps), check.dynamic
	}
	if !scan.Covers(ix.App, "") {
		return ChannelAttestation{}, nil, check.dynamic
	}
	sort.Strings(check.external)
	return ChannelAttestation{app: ix.App, external: slices.Compact(check.external), contextPath: check.contextPath}, nil, check.dynamic
}

func (c *registrationChannels) launchSource() []string {
	e := c.ix.App.Classes[c.start]
	if e == nil {
		return []string{"Start-Class is unavailable for main-method analysis"}
	}
	for _, m := range e.Class.Methods {
		if m.Name == "<clinit>" {
			return []string{c.start + ": class initializer can change startup before main"}
		}
	}
	for _, m := range e.Class.Methods {
		if m.Name != "main" || m.Descriptor != "([Ljava/lang/String;)V" {
			continue
		}
		if defaultBootMain(c.start, m) {
			return nil
		}
		break
	}
	return []string{c.start + ": main must launch only Start-Class with SpringApplication.run(Class, String[])"}
}

func defaultBootMain(start string, m *classfile.Member) bool {
	const launch = "(Ljava/lang/Class;[Ljava/lang/String;)Lorg/springframework/context/ConfigurableApplicationContext;"
	const loadFirstLocal, pop, ret = 0x2a, 0x57, 0xb1
	if m.Code == nil || m.Code.Err != nil || m.Access&(classfile.AccPublic|classfile.AccStatic) != classfile.AccPublic|classfile.AccStatic ||
		len(m.Code.Handlers) != 0 || len(m.Code.Refs) != 2 {
		return false
	}
	literal, call := m.Code.Refs[0], m.Code.Refs[1]
	class, ok := literal.Const.(classfile.ClassConst)
	return ok && class.Name == start &&
		m.Code.MatchesOpcodes(literal.Op, loadFirstLocal, classfile.OpInvokestatic, pop, ret) &&
		call.Member.Owner == springApplication && call.Member.Name == "run" && call.Member.Descriptor == launch
}

// Metadata the framework and JDK consume independently of component
// scanning. A dependency's class registrations must name a modeled
// provider from that library. Artifact filenames alone grant no proof.
func (c *registrationChannels) classpathMetadata() []string {
	var gaps []string
	eachResource(c.ix.App, func(name string, data []byte) {
		if registrationResource(name) && strings.TrimSpace(string(data)) != "" {
			gaps = append(gaps, name+": application registration metadata needs Spring evidence")
		}
	})
	war := strings.HasSuffix(c.launcher, ".WarLauncher")
	eachLibMeta(c.ix.App, func(name string, files []appjar.LibFile) {
		if !registrationResource(name) || strings.HasSuffix(name, ".xml") && !war {
			return
		}
		for _, file := range files {
			if strings.TrimSpace(string(file.Data)) == "" {
				continue
			}
			if name == springComponents || strings.HasSuffix(name, ".xml") {
				gaps = append(gaps, file.Jar+"!"+name+": component indexing changes the classes scanned")
				continue
			}
			for _, registration := range metadataProviders(name, file.Data) {
				if nonRegistrationFactory(registration.key) {
					continue
				}
				class := strings.ReplaceAll(registration.provider, ".", "/")
				if name == springFactories || strings.HasSuffix(name, ".imports") {
					class = c.springProviderClass(class)
				}
				if !c.registers(name, registration.key, class) {
					continue
				}
				if !c.modeledProvider(class, file.Jar) {
					if telemetryProvider(class) {
						for _, why := range c.telemetryWhy {
							gaps = append(gaps, file.Jar+"!"+name+": "+why)
						}
						continue
					}
					gaps = append(gaps, file.Jar+"!"+name+": unsupported provider "+registration.provider+c.providerRefusal(class, file.Jar))
				}
			}
		}
	})
	return gaps
}

// Spring reads the exact class resource first, then tries a dollar sign
// at the final dot. A second dotted boundary does not resolve on the JVM.
func (c *registrationChannels) springProviderClass(class string) string {
	if c.ix.App.Classes[class] != nil {
		return class
	}
	i := strings.LastIndexByte(class, '/')
	if i < 0 {
		return class
	}
	outer := class[:i]
	inner := outer + "$" + class[i+1:]
	if e := c.ix.App.Classes[inner]; e != nil && c.ix.App.OrdinaryClass(inner) {
		for _, member := range e.Class.InnerClasses {
			if member.Inner == inner && member.Outer == outer {
				return inner
			}
		}
	}
	return class
}

func registrationResource(name string) bool {
	switch {
	case name == springFactories || name == springComponents || name == "WEB-INF/web.xml" ||
		name == "META-INF/web-fragment.xml" || name == "META-INF/context.xml":
		return true
	case strings.HasPrefix(name, springImports) && strings.HasSuffix(name, ".imports"):
		return true
	case strings.HasPrefix(name, "META-INF/services/"):
		api := strings.TrimPrefix(name, "META-INF/services/")
		switch api {
		case "jakarta.servlet.ServletContainerInitializer", "javax.servlet.ServletContainerInitializer",
			"org.springframework.boot.BootstrapRegistryInitializer", "org.springframework.boot.env.EnvironmentPostProcessor",
			"org.springframework.context.ApplicationContextInitializer":
			return true
		}
	}
	return false
}

type metadataRegistration struct{ key, provider string }

func metadataProviders(name string, data []byte) []metadataRegistration {
	var registrations []metadataRegistration
	text := strings.NewReplacer("\\\r\n", "", "\\\n", "").Replace(string(data))
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "!") {
			continue
		}
		var key string
		if name == springFactories {
			key, line, _ = strings.Cut(line, "=")
			if line == "" {
				if k, v, ok := strings.Cut(key, ":"); ok {
					key, line = k, v
				} else {
					line = key
					key = ""
				}
			}
		}
		for _, provider := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\r' }) {
			registrations = append(registrations, metadataRegistration{strings.TrimSpace(key), provider})
		}
	}
	return registrations
}

// registers reports whether Spring registers the provider at all. A
// provider Spring never loads can neither change a route nor supply a
// bean, so it is not judged. Two things decide that from the archive
// alone: Spring Boot 3 and later read auto-configurations only from the
// AutoConfiguration.imports files, so spring.factories'
// EnableAutoConfiguration key registers nothing when the packaged
// AutoConfigurationImportSelector never asks for it; and Spring applies
// a configuration's class-level conditions before registering anything
// from it, so one the fold table decides false is skipped. Everything
// else (a condition that needs a boot, a property with no reference
// configuration) leaves the provider to be judged.
func (c *registrationChannels) registers(resource, key, class string) bool {
	if resource == springFactories && key == enableAutoConfiguration && !c.factoriesAutoConfigurationRead() {
		return false
	}
	return !conditionGatedRegistration(resource, key) || !c.ix.InactiveByOwnCondition(class)
}

const enableAutoConfiguration = "org.springframework.boot.autoconfigure.EnableAutoConfiguration"

// factoriesAutoConfigurationRead reports whether the packaged Spring Boot
// reads auto-configurations from spring.factories. Boot 2 does it in
// AutoConfigurationImportSelector through
// SpringFactoriesLoader.loadFactoryNames; Boot 3 and later dropped it.
// Any doubt (no selector, several definitions, unreadable code) is a
// yes.
func (c *registrationChannels) factoriesAutoConfigurationRead() bool {
	if c.factoriesRead != nil {
		return *c.factoriesRead
	}
	read := true
	const selector = "org/springframework/boot/autoconfigure/AutoConfigurationImportSelector"
	if e := c.ix.App.Classes[selector]; e != nil && e.Class != nil && c.ix.App.ClassIssue(selector) == "" {
		read = false
		loads := func(r classfile.MemberRef) bool {
			return r.Owner == "org/springframework/core/io/support/SpringFactoriesLoader" && r.Name == "loadFactoryNames"
		}
		for _, m := range e.Class.Methods {
			if m.Code == nil {
				continue
			}
			if m.Code.Err != nil {
				read = true
			}
			for _, ref := range m.Code.Refs {
				if loads(ref.Member) {
					read = true
				}
				if h, ok := ref.Const.(classfile.MethodHandle); ok && loads(h.Ref) {
					read = true
				}
			}
		}
		for _, b := range e.Class.Bootstrap {
			for _, arg := range b.Args {
				if h, ok := arg.(classfile.MethodHandle); ok && loads(h.Ref) {
					read = true
				}
			}
		}
	}
	c.factoriesRead = &read
	return read
}

// conditionGatedRegistration reports whether Spring processes the
// providers registered under this metadata key as configuration classes,
// applying their class-level conditions before registering anything:
// auto-configurations and management-context configurations. Other
// spring.factories keys (listeners, initializers, environment post
// processors) are instantiated directly, and conditions on them mean
// nothing.
func conditionGatedRegistration(resource, key string) bool {
	switch {
	case resource == springFactories:
		return key == enableAutoConfiguration
	case strings.HasSuffix(resource, ".imports"):
		base := resource[strings.LastIndexByte(resource, '/')+1:]
		return base == "org.springframework.boot.autoconfigure.AutoConfiguration.imports" ||
			strings.HasSuffix(base, ".ManagementContextConfiguration.imports")
	}
	return false
}

func nonRegistrationFactory(key string) bool {
	switch key {
	case "org.springframework.beans.factory.generator.BeanRegistrationContributionProvider",
		"org.springframework.beans.factory.aot.BeanRegistrationAotProcessor",
		"org.springframework.beans.factory.aot.BeanFactoryInitializationAotProcessor",
		"org.springframework.boot.diagnostics.FailureAnalyzer",
		"org.springframework.data.core.CustomCollectionRegistrar",
		"org.springframework.data.util.CustomCollectionRegistrar",
		"org.springframework.data.web.config.SpringDataJacksonModules",
		"org.springframework.beans.BeanInfoFactory":
		return true
	}
	return false
}

func (c *registrationChannels) modeledProvider(class, jar string) bool {
	entry := c.ix.App.Classes[class]
	if entry == nil || entry.Origin == appjar.OriginApp {
		return false
	}
	if telemetryProvider(class) && entry.Origin == jar {
		return c.telemetryModeled(class, jar)
	}
	family := c.cat.FrameworkOf(class)
	if entry.Origin == jar {
		if strings.HasPrefix(family, "spring-") || c.cat.IsSelfContained(family) {
			return true
		}
		switch class {
		case "ch/qos/logback/classic/servlet/LogbackServletContainerInitializer",
			"org/apache/tomcat/websocket/server/WsSci":
			return true
		}
	} else if c.cat.IsSelfContained(family) || class == "org/springframework/boot/autoconfigure/context/PropertyPlaceholderAutoConfiguration" {
		// Split framework assemblies can declare a provider from a
		// sibling artifact. Require an actual class from the declaring
		// framework in that jar as well.
		for name, e := range c.ix.App.Classes {
			supplier := c.cat.FrameworkOf(name)
			if e.Origin == jar && (supplier == family || supplier == "spring-cloud" && family == "spring-boot") {
				return true
			}
		}
	}
	// These library providers register their own metrics, annotations
	// and actuator facilities. They do not scan application controllers.
	if entry.Origin == jar && slices.Contains(resilienceProviders, class) {
		return true
	}
	// A telemetry or similar library that decorates clients, data
	// sources and meters is admitted per provider, when its code is
	// proven to leave the application's routes alone.
	return entry.Origin == jar && c.cat.IsRouteChecked(family) && c.routeEffect(class, jar) == "" && c.entryProperty(family) == ""
}

// providerRefusal says why a route-checked provider was refused.
func (c *registrationChannels) providerRefusal(class, jar string) string {
	entry := c.ix.App.Classes[class]
	if entry == nil || entry.Origin != jar || !c.cat.IsRouteChecked(c.cat.FrameworkOf(class)) {
		return ""
	}
	if effect := c.routeEffect(class, jar); effect != "" {
		return " (reaches " + strings.ReplaceAll(effect, "/", ".") + ", which can change the application's routes)"
	}
	if key := c.entryProperty(c.cat.FrameworkOf(class)); key != "" {
		return " (" + key + " registers entry points by name that no operation accounts for)"
	}
	return ""
}

var resilienceProviders = []string{
	"io/github/resilience4j/springboot3/verifier/autoconfigure/SpringBootVerifierFailureAnalyzer",
	"io/github/resilience4j/springboot3/verifier/autoconfigure/SpringBoot3VerifierAutoConfiguration",
	"io/github/resilience4j/springboot3/bulkhead/autoconfigure/BulkheadAutoConfiguration",
	"io/github/resilience4j/springboot3/bulkhead/autoconfigure/BulkheadMetricsAutoConfiguration",
	"io/github/resilience4j/springboot3/bulkhead/autoconfigure/ThreadPoolBulkheadMetricsAutoConfiguration",
	"io/github/resilience4j/springboot3/retry/autoconfigure/RetryAutoConfiguration",
	"io/github/resilience4j/springboot3/retry/autoconfigure/RetryMetricsAutoConfiguration",
	"io/github/resilience4j/springboot3/circuitbreaker/autoconfigure/CircuitBreakerAutoConfiguration",
	"io/github/resilience4j/springboot3/circuitbreaker/autoconfigure/CircuitBreakerStreamEventsAutoConfiguration",
	"io/github/resilience4j/springboot3/circuitbreaker/autoconfigure/CircuitBreakerMetricsAutoConfiguration",
	"io/github/resilience4j/springboot3/circuitbreaker/autoconfigure/CircuitBreakersHealthIndicatorAutoConfiguration",
	"io/github/resilience4j/springboot3/ratelimiter/autoconfigure/RateLimiterAutoConfiguration",
	"io/github/resilience4j/springboot3/ratelimiter/autoconfigure/RateLimiterMetricsAutoConfiguration",
	"io/github/resilience4j/springboot3/ratelimiter/autoconfigure/RateLimitersHealthIndicatorAutoConfiguration",
	"io/github/resilience4j/springboot3/timelimiter/autoconfigure/TimeLimiterAutoConfiguration",
	"io/github/resilience4j/springboot3/timelimiter/autoconfigure/TimeLimiterMetricsAutoConfiguration",
	"io/github/resilience4j/springboot3/micrometer/autoconfigure/TimerAutoConfiguration",
	"io/github/resilience4j/springboot3/scheduled/threadpool/autoconfigure/ContextAwareScheduledThreadPoolAutoConfiguration",
}

func (c *registrationChannels) routingProperties() []string {
	var gaps []string
	for _, name := range duplicatePackagedConfiguration(c.ix.App) {
		gaps = append(gaps, name+": duplicate packaged configuration resource")
	}
	c.ix.eachPackagedConfiguration(func(label string, keys []string, err error) {
		gaps = append(gaps, c.checkRoutingProperties(label, keys, err)...)
	})
	return append(gaps, c.routingReference()...)
}

// routeProperties are Spring properties that move or replace the
// application's routes. Like every Spring property they can be set
// outside the jar, so each is read from the reference configuration
// (reference.go), whether or not the jar sets it.
var routeProperties = []string{
	"spring.mvc.servlet.path", "spring.webflux.base-path", "server.context-path",
	"spring.data.rest.base-path", "spring.jersey.application-path",
	"spring.main.sources", "spring.main.web-application-type",
}

// routingReference decides the route prefix and refuses the properties
// that change registration, against the reference configuration. With
// none given nothing is decided: the properties are recorded on the
// Index and the report states the gap once for the run.
func (c *registrationChannels) routingReference() []string {
	if problem := c.ix.ReferenceProblem(); problem != "" {
		return []string{problem}
	}
	var gaps []string
	for _, key := range routeProperties {
		if d := c.ix.Property(key); d.Decided && d.Set {
			gaps = append(gaps, key+" is set in the reference configuration and changes route registration")
		} else if !d.Decided && c.ix.Reference != nil {
			gaps = append(gaps, d.Why)
		}
	}
	switch d := c.ix.Property(servletContextPath); {
	case !d.Decided:
		if c.ix.Reference != nil {
			gaps = append(gaps, d.Why)
		}
	case !d.Set || d.Value == "":
	case len(c.external) != 0:
		gaps = append(gaps, servletContextPath+": the application imports further configuration (spring.config.import), which a packaged-jar assessment does not claim to have followed")
	case c.ix.App.Classes["org/springframework/web/servlet/DispatcherServlet"] == nil:
		gaps = append(gaps, servletContextPath+" requires a Spring MVC servlet application")
	default:
		if prefix, literal := literalContextPath(d.Value); literal {
			c.contextPath = prefix
		} else {
			gaps = append(gaps, servletContextPath+" is not a literal path")
		}
	}
	return gaps
}

func (c *registrationChannels) checkRoutingProperties(label string, keys []string, err error) []string {
	if err != nil {
		return []string{label + ": " + err.Error()}
	}
	var gaps []string
	for _, key := range keys {
		switch routingPropertyKey(key) {
		case "springconfigimport":
			c.external = append(c.external, label+": "+key+" can supply additional configuration outside this assessment")
		case "servercontextpath", "springmvcservletpath", "springwebfluxbasepath",
			"springdatarestbasepath", "springjerseyapplicationpath",
			"springconfigname", "springconfiglocation", "springconfigadditionallocation",
			"springmainsources", "springmainwebapplicationtype":
			gaps = append(gaps, label+": "+key+" changes route registration or its configuration")
		}
	}
	return gaps
}

var relaxedRoutingProperty = strings.NewReplacer("_", "", "-", "", ".", "")

func routingPropertyKey(key string) string {
	return relaxedRoutingProperty.Replace(strings.ToLower(key))
}

// Model ordinary URI path segments. The servlet container removes a
// single trailing slash, including "/" for the root context.
func literalContextPath(value string) (string, bool) {
	rest, ok := strings.CutPrefix(value, "/")
	if !ok {
		return "", false
	}
	if rest == "" {
		return "", true
	}
	for part := range strings.SplitSeq(strings.TrimSuffix(rest, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
		for _, ch := range part {
			if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' ||
				ch == '-' || ch == '.' || ch == '_' || ch == '~') {
				return "", false
			}
		}
	}
	return strings.TrimSuffix(value, "/"), true
}

var unmodeledHandlerTypes = []string{
	"org/springframework/web/servlet/function/RouterFunction",
	"org/springframework/web/reactive/function/server/RouterFunction",
	"org/springframework/web/HttpRequestHandler",
	"org/springframework/web/servlet/mvc/Controller",
	"org/springframework/web/servlet/HandlerMapping",
	"org/springframework/web/reactive/HandlerMapping",
	"org/springframework/boot/web/servlet/ServletRegistrationBean",
	"org/springframework/boot/web/server/servlet/ServletRegistrationBean",
	"jakarta/servlet/Servlet", "javax/servlet/Servlet",
}

var registrationHooks = []string{
	"org/springframework/context/ApplicationContextInitializer",
	"org/springframework/boot/web/servlet/ServletContextInitializer",
	"org/springframework/boot/web/server/servlet/ServletContextInitializer",
	"org/springframework/boot/web/server/WebServerFactory",
	"org/springframework/boot/web/server/WebServerFactoryCustomizer",
	"org/springframework/boot/web/servlet/server/ServletWebServerFactory",
	"org/springframework/boot/web/server/servlet/ServletWebServerFactory",
	"org/springframework/beans/factory/support/BeanDefinitionRegistryPostProcessor",
	"org/springframework/beans/factory/config/BeanFactoryPostProcessor",
	"org/springframework/context/annotation/ImportBeanDefinitionRegistrar",
	"org/springframework/context/annotation/ImportSelector",
	"org/springframework/boot/BootstrapRegistryInitializer",
	"org/springframework/boot/env/EnvironmentPostProcessor",
	"jakarta/servlet/ServletContainerInitializer", "javax/servlet/ServletContainerInitializer",
}

var webRegistrationPackages = []string{
	"org/springframework/web/",
	"org/springframework/boot/web/",
	"org/springframework/boot/webmvc/",
	"org/springframework/boot/webflux/",
}

// ScopedMVCAdviceType is a contract that uses the advice bean's own
// selectors when Spring invokes it through MVC's controller advice.
func ScopedMVCAdviceType(name string) bool {
	switch name {
	case "org/springframework/web/servlet/mvc/method/annotation/RequestBodyAdvice",
		"org/springframework/web/servlet/mvc/method/annotation/RequestBodyAdviceAdapter",
		"org/springframework/web/servlet/mvc/method/annotation/ResponseBodyAdvice",
		"org/springframework/web/servlet/mvc/method/annotation/ResponseEntityExceptionHandler":
		return true
	}
	return false
}

// MVC and Boot web bean contracts are registration channels. Admit only
// the roles the route assessment and closure understand, including the
// inherited contracts on a concrete bean or factory product.
func (c *registrationChannels) unsupportedWebBeanType(name string) string {
	for _, typ := range append([]string{name}, c.ix.Supers(name)...) {
		switch typ {
		case "org/springframework/web/WebApplicationInitializer",
			"org/springframework/boot/web/servlet/support/SpringBootServletInitializer":
			// The JarLauncher invokes the checked main. An external
			// servlet container can instead invoke these initializers.
			if c.launcher != "org.springframework.boot.loader.JarLauncher" &&
				c.launcher != "org.springframework.boot.loader.launch.JarLauncher" {
				return typ
			}
			continue
		}
		// These contracts govern outbound clients and have no MVC
		// registration role.
		if strings.HasPrefix(typ, "org/springframework/web/client/") ||
			strings.HasPrefix(typ, "org/springframework/web/reactive/function/client/") ||
			strings.HasPrefix(typ, "org/springframework/boot/web/client/") {
			continue
		}
		if !slices.ContainsFunc(webRegistrationPackages, func(p string) bool { return strings.HasPrefix(typ, p) }) {
			continue
		}
		if ScopedMVCAdviceType(typ) {
			continue
		}
		switch typ {
		// The configurer's overridden callbacks are checked separately.
		case webMVCConfigurer:
		// Closure reaches installed interceptors through their registry or mapped bean.
		case "org/springframework/web/servlet/HandlerInterceptor",
			"org/springframework/web/servlet/AsyncHandlerInterceptor",
			"org/springframework/web/servlet/handler/MappedInterceptor":
		// These Boot markers delegate to ordinary mapped controller methods.
		case "org/springframework/boot/web/servlet/error/ErrorController",
			"org/springframework/boot/webmvc/error/ErrorController":
		// Locale resolution does not contribute mappings or dispatch adapters.
		case "org/springframework/web/servlet/LocaleResolver",
			"org/springframework/web/servlet/LocaleContextResolver",
			"org/springframework/web/servlet/i18n/AbstractLocaleResolver",
			"org/springframework/web/servlet/i18n/AbstractLocaleContextResolver",
			"org/springframework/web/servlet/i18n/AcceptHeaderLocaleResolver",
			"org/springframework/web/servlet/i18n/SessionLocaleResolver":
		default:
			return typ
		}
	}
	return ""
}

func (c *registrationChannels) beanRegistrations() []string {
	var gaps []string
	ix := c.ix
	classes := ix.App.AppClasses()
	webContracts, possibleProducts := map[string]string{}, map[string]string{}
	for _, name := range classes {
		typ := c.unsupportedWebBeanType(name)
		if typ == "" {
			continue
		}
		webContracts[name] = typ
		if ix.App.Classes[name].Class.Access&(classfile.AccInterface|classfile.AccAbstract) != 0 {
			continue
		}
		// Spring can find the runtime type of an instantiated factory
		// bean even when its declared return type is an unrelated
		// interface. Refuse a compatible unmodeled application type.
		for _, product := range append([]string{name}, ix.Supers(name)...) {
			if product != "java/lang/Object" && possibleProducts[product] == "" {
				possibleProducts[product] = typ
			}
		}
	}
	seen := map[[2]string]bool{}
	var decided []*FilterRegistration
	add := func(class, name, reason string) {
		id := [2]string{class, name}
		if seen[id] {
			return
		}
		seen[id] = true
		c.dynamic = append(c.dynamic, DynamicRegistration{Class: class, Name: name, Reason: reason})
		gaps = append(gaps, name+": "+reason)
	}
	for _, name := range classes {
		if c.scan.Covers(ix.App, "") && !c.scan.Covers(ix.App, name) {
			continue
		}
		cl := ix.App.Classes[name].Class
		for _, method := range ix.unsupportedMVCCallbacks(name) {
			add(name, name+"."+method, "WebMvcConfigurer override can change route registration")
		}
		anns := ix.ClassAnnotations(name)
		if cl.Access&classfile.AccEnum != 0 && ix.Has(anns, AnnController) {
			gaps = append(gaps, name+": enum controller registration is unsupported")
		}
		if c.scan.Registers(ix.App, name) || !c.scan.Covers(ix.App, "") && ix.Has(anns, AnnComponent) {
			if kind := c.handlerType(name); kind != "" && kind != AnnController && kind != AnnControllerAdv {
				add(name, name, "component implements "+kind)
			}
			if typ := webContracts[name]; typ != "" {
				add(name, name, "component uses unmodeled Spring web contract "+typ)
			}
			if why := c.errorControllerGap(name); why != "" {
				add(name, name, "component "+why)
			}
			for _, hook := range registrationHooks {
				if ix.IsA(name, hook) {
					add(name, name, "component implements "+hook)
				}
			}
		}
		for _, m := range cl.Methods {
			member := name + "." + m.Name
			if ix.Has(m.Annotations, AnnBean) {
				_, desc := classfile.SplitDescriptor(m.Descriptor)
				products := classfile.DescriptorClasses(desc)
				reg, wrapper, refusal := DecideFilterRegistration(ix, name, m)
				filter := wrapper && refusal == ""
				if reg != nil {
					decided = append(decided, reg)
				}
				for _, product := range products {
					if filter && filterRegistrationType(product) {
						continue
					}
					if refusal != "" && filterRegistrationType(product) {
						// Named for what the model cannot decide, and not only
						// for the type.
						add(name, member, "@Bean "+refusal)
						continue
					}
					if kind := c.handlerType(product); kind != "" {
						add(name, member, "@Bean returns "+product+" ("+kind+")")
					}
					if why := c.errorControllerProduct(m, product); why != "" {
						add(name, member, "@Bean "+why)
					}
					if typ := c.unsupportedWebBeanType(product); typ != "" {
						add(name, member, "@Bean returns unmodeled Spring web contract "+typ)
					}
					if typ := possibleProducts[product]; typ != "" {
						add(name, member, "@Bean can provide an application implementation of unmodeled Spring web contract "+typ)
					}
					if ix.IsA(product, webMVCConfigurer) {
						if product == webMVCConfigurer {
							known := false
							if m.Code != nil {
								for _, r := range m.Code.Refs {
									if r.Op == classfile.OpNew && ix.IsA(r.Class, webMVCConfigurer) {
										known = true
										for _, callback := range ix.unsupportedMVCCallbacks(r.Class) {
											add(name, member, "@Bean installs a WebMvcConfigurer with "+callback)
										}
									}
								}
							}
							if !known {
								add(name, member, "@Bean WebMvcConfigurer implementation is unresolved")
							}
						} else {
							for _, callback := range ix.unsupportedMVCCallbacks(product) {
								add(name, member, "@Bean installs a WebMvcConfigurer with "+callback)
							}
						}
					}
					for _, hook := range registrationHooks {
						if ix.IsA(product, hook) {
							add(name, member, "@Bean returns registration hook "+product)
						}
					}
					if product == "java/lang/Object" || ix.IsA(product, "org/springframework/beans/factory/FactoryBean") {
						add(name, member, "@Bean product type does not identify what Spring registers")
					}
				}
				if m.Code != nil {
					for _, ref := range m.Code.Refs {
						if ref.Op == classfile.OpNew {
							if kind := c.handlerType(ref.Class); kind == AnnController || kind == AnnControllerAdv {
								add(name, member, "@Bean constructs "+ref.Class+" ("+kind+")")
							}
							if typ := c.unsupportedWebBeanType(ref.Class); typ != "" &&
								!(filter && filterRegistrationType(ref.Class)) &&
								!(refusal != "" && filterRegistrationType(ref.Class)) &&
								slices.ContainsFunc(products, func(p string) bool { return ix.IsA(ref.Class, p) }) {
								add(name, member, "@Bean constructs product with unmodeled Spring web contract "+typ)
							}
						}
					}
				}
			}
			if m.Code == nil {
				continue
			}
			for _, ref := range m.Code.Refs {
				switch owner := ref.Member.Owner; {
				case owner == "org/springframework/web/servlet/function/RouterFunctions" ||
					owner == "org/springframework/web/reactive/function/server/RouterFunctions":
					add(name, member, "calls "+owner)
				case ref.Member.Name == "registerMapping" &&
					(strings.Contains(owner, "HandlerMapping") || strings.Contains(owner, "HandlerMethodMapping")):
					add(name, member, "calls "+owner+".registerMapping")
				case strings.HasPrefix(owner, "org/springframework/") &&
					slices.Contains([]string{"registerBean", "registerBeanDefinition", "registerSingleton", "addBeanFactoryPostProcessor"}, ref.Member.Name):
					add(name, member, "calls "+owner+"."+ref.Member.Name)
				case owner == "java/lang/System" && (ref.Member.Name == "setProperty" || ref.Member.Name == "setProperties"):
					add(name, member, "sets JVM properties that can change route registration")
				case owner == springApplication && (ref.Member.Name == "addPrimarySources" || ref.Member.Name == "setSources"):
					add(name, member, "sets additional SpringApplication sources")
				case (ref.Member.Name == "loadClass" || ref.Member.Name == "defineClass") && ix.IsA(owner, classLoaderFactory):
					add(name, member, "uses a custom class-loading channel through "+owner+"."+ref.Member.Name)
				}
			}
		}
	}
	// Filters of equal order run in bean registration order, which the
	// model does not decide.
	for i, a := range decided {
		for _, b := range decided[i+1:] {
			if a.EffectiveOrder() == b.EffectiveOrder() {
				for _, r := range []*FilterRegistration{a, b} {
					other := b
					if r == b {
						other = a
					}
					add(r.Class, r.Class+"."+r.Method, fmt.Sprintf("@Bean FilterRegistrationBean has the same order (%d) as %s.%s: the order between them is the beans' registration order, which the model does not decide",
						r.EffectiveOrder(), other.Class, other.Method))
				}
			}
		}
	}
	return gaps
}

var errorControllerTypes = []string{
	"org/springframework/boot/web/servlet/error/ErrorController",
	"org/springframework/boot/webmvc/error/ErrorController",
}

func errorController(ix *Index, class string) bool {
	return slices.ContainsFunc(errorControllerTypes, func(t string) bool { return ix.IsA(class, t) })
}

// errorControllerGap explains why the error dispatch of an application
// that registers this class is not decided ("" when it is). An
// ErrorController replaces Boot's BasicErrorController (which rt/web
// models), so what a failing request answers is whatever the
// application's controller maps at the error path, server.error.path
// (default /error), decided like every Spring property against the
// reference configuration; one that maps none leaves the dispatch with
// no handler, which is nothing the model records. A class that extends
// BasicErrorController is refused as an unmodeled web contract.
func (c *registrationChannels) errorControllerGap(class string) string {
	e := c.ix.App.Classes[class]
	if e == nil || e.Class.Access&(classfile.AccInterface|classfile.AccAbstract) != 0 || !errorController(c.ix, class) {
		return ""
	}
	d := c.ix.Property(errorPathProperty)
	if !d.Decided {
		why := "implements ErrorController, and the error path it must map (" + errorPathProperty + ") is not decided"
		if c.ix.Reference != nil {
			why += ": " + d.Why
		}
		return why
	}
	errorPath := "/error"
	if d.Set && d.Value != "" {
		errorPath = d.Value
	}
	// A mapping written with placeholders, as BasicErrorController's own
	// ${server.error.path:${error.path:/error}}, is resolved against the
	// reference configuration the way Spring resolves it, and counts only
	// where it lands on the error path.
	if c.errorMapped == nil {
		c.errorMapped = map[string]string{}
		for _, op := range c.ix.Operations() {
			if op.Kind != "http" {
				continue
			}
			path, why := c.resolvedMapping(op.Path)
			switch {
			case why != "":
				if c.errorMapped[op.Class] == "" {
					c.errorMapped[op.Class] = why
				}
			case path == errorPath:
				c.errorMapped[op.Class] = mapsErrorPath
			}
		}
	}
	switch why := c.errorMapped[class]; why {
	case mapsErrorPath:
		return ""
	case "":
		return "implements ErrorController and maps no " + errorPath + " handler (the error path): what a failing request answers is not modeled"
	default:
		return "implements ErrorController, and whether it maps the error path " + errorPath + " is not decided: " + why
	}
}

// mapsErrorPath marks, in errorMapped, a class that maps the error path.
const mapsErrorPath = "\x00maps"

// resolvedMapping is a request mapping's path with its placeholders
// resolved, as Spring resolves them before registering it. The operation
// scan writes "${...}" with a leading slash, which Spring adds only when
// the resolved path has none.
func (c *registrationChannels) resolvedMapping(path string) (string, string) {
	if !strings.Contains(path, "${") {
		return path, ""
	}
	d := c.ix.ResolvePlaceholders(strings.TrimPrefix(path, "/"))
	if !d.Decided {
		return "", d.Why
	}
	if !strings.HasPrefix(d.Value, "/") {
		return "/" + d.Value, ""
	}
	return d.Value, ""
}

const errorPathProperty = "server.error.path"

// errorControllerProduct is errorControllerGap for a bean method's
// product: the allocated class when the method shows it, otherwise the
// declared type, which names nothing the model can check.
func (c *registrationChannels) errorControllerProduct(m *classfile.Member, product string) string {
	if !errorController(c.ix, product) || c.unsupportedWebBeanType(product) != "" {
		return ""
	}
	if m.Code != nil && m.Code.Err == nil && m.Code.ReturnAllocation != "" && c.ix.App.Classes[m.Code.ReturnAllocation] != nil {
		return c.errorControllerGap(m.Code.ReturnAllocation)
	}
	if e := c.ix.App.Classes[product]; e != nil && e.Class.Access&(classfile.AccInterface|classfile.AccAbstract) == 0 {
		return c.errorControllerGap(product)
	}
	return "returns " + product + ", whose error mapping the method does not show"
}

func filterRegistrationType(name string) bool {
	return name == "org/springframework/boot/web/servlet/FilterRegistrationBean" ||
		name == "org/springframework/boot/web/server/servlet/FilterRegistrationBean"
}

func abstractFilterRegistrationType(name string) bool {
	return name == "org/springframework/boot/web/servlet/AbstractFilterRegistrationBean" ||
		name == "org/springframework/boot/web/server/servlet/AbstractFilterRegistrationBean"
}

// Only these extension methods have assessment rules that preserve the
// named route inventory. Every other override requires JVM registration
// evidence, including methods introduced by a newer Spring interface.
func (ix *Index) unsupportedMVCCallbacks(class string) []string {
	if !ix.IsA(class, webMVCConfigurer) || class == webMVCConfigurer {
		return nil
	}
	iface := ix.App.Classes[webMVCConfigurer]
	if iface == nil {
		return nil // discovery reports the missing interface
	}
	declared := map[string]*classfile.Member{}
	for _, method := range iface.Class.Methods {
		declared[method.Name+method.Descriptor] = method
	}
	var unsupported []string
	seen := map[string]bool{}
	for _, name := range append([]string{class}, ix.Supers(class)...) {
		entry := ix.App.Classes[name]
		if entry == nil || name == webMVCConfigurer {
			continue
		}
		// An erased bridge can be the actual override of an interface
		// slot even when the user-declared return type is more specific.
		for _, method := range entry.Class.Methods {
			signature := method.Name + method.Descriptor
			if declared[signature] == nil || seen[signature] ||
				method.Access&(classfile.AccAbstract|classfile.AccStatic|classfile.AccPrivate) != 0 {
				continue
			}
			seen[signature] = true
			switch signature {
			case "addInterceptors(Lorg/springframework/web/servlet/config/annotation/InterceptorRegistry;)V",
				"addFormatters(Lorg/springframework/format/FormatterRegistry;)V",
				"addArgumentResolvers(Ljava/util/List;)V",
				"addReturnValueHandlers(Ljava/util/List;)V":
				continue
			case "configurePathMatch(Lorg/springframework/web/servlet/config/annotation/PathMatchConfigurer;)V":
				if method.Code != nil && onlyTrailingSlashMatch(method) {
					continue
				}
			}
			unsupported = append(unsupported, method.Name)
		}
	}
	return unsupported
}

// Matching the trailing-slash spelling does not change the declared
// mapping prefix. Other path-match customizations need a runtime witness.
func onlyTrailingSlashMatch(m *classfile.Member) bool {
	for _, r := range m.Code.Refs {
		if r.Member.Owner == "java/lang/Boolean" && r.Member.Name == "valueOf" ||
			r.Member.Owner == "org/springframework/web/servlet/config/annotation/PathMatchConfigurer" &&
				r.Member.Name == "setUseTrailingSlashMatch" {
			continue
		}
		return false
	}
	return m.Code.Err == nil
}

func (c *registrationChannels) handlerType(name string) string {
	ix := c.ix
	for _, kind := range unmodeledHandlerTypes {
		if ix.IsA(name, kind) {
			return kind
		}
	}
	if ix.Has(ix.controllerTypeAnnotations(name), AnnController) {
		return AnnController
	}
	if ix.Has(ix.ClassAnnotations(name), AnnControllerAdv) {
		return AnnControllerAdv
	}
	return ""
}
