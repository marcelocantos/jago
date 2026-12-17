// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import (
	"fmt"
	"strings"
)

// OnCloudPlatformCondition and the two DispatcherServlet conditions,
// recorded from spring-boot 3.5.16 and spring-boot-autoconfigure 3.5.16.
//
// CloudPlatform.isActive reads spring.main.cloud-platform. A non-nil
// value matches by equalsIgnoreCase on the enum name and does not call
// isDetected. A nil value calls isDetected. containsProperty is Env.Get's
// presence bit, including a present empty value.
//
// KUBERNETES.isDetected reads the systemEnvironment PropertySource
// (ConfigurableEnvironment.getPropertySources), which Env.Get cannot
// separate from other sources, so that detection is refused by name.
// Naming the platform in spring.main.cloud-platform still matches,
// because isEnforced returns before isDetected.

const (
	cloudPlatformKey        = "spring.main.cloud-platform"
	dispatcherServletName   = "dispatcherServlet"
	dispatcherServletType   = "org/springframework/web/servlet/DispatcherServlet"
	servletRegistrationName = "dispatcherServletRegistration"
	servletRegistrationType = "org/springframework/boot/web/servlet/ServletRegistrationBean"
)

// cloudDetect is how isDetected combines containsProperty checks.
// allOf is every key (AZURE_APP_SERVICE). Otherwise one present key
// is enough, and an empty key list is never detected (NONE).
type cloudDetect struct {
	keys  []string
	allOf bool
	// refuse is set when isDetected cannot be evaluated from Env.Get.
	refuse string
}

func onCloudPlatform(ctx *Context, g *Guard) (bool, error) {
	platform := g.Attrs["value"]
	det, known := cloudPlatforms[platform]
	if !known {
		return false, fmt.Errorf("OnCloudPlatformCondition value %q is not a CloudPlatform recorded from spring-boot 3.5.16", platform)
	}
	prop, has := ctx.Env.Get(cloudPlatformKey)
	if has {
		// isEnforced: name().equalsIgnoreCase(property). A present
		// value, even empty, skips isDetected.
		return strings.EqualFold(platform, prop), nil
	}
	if det.refuse != "" {
		return false, fmt.Errorf("OnCloudPlatformCondition value %q is not modelled: %s", platform, det.refuse)
	}
	if len(det.keys) == 0 {
		return false, nil // NONE.isDetected
	}
	if det.allOf {
		for _, k := range det.keys {
			if _, ok := ctx.Env.Get(k); !ok {
				return false, nil
			}
		}
		return true, nil
	}
	for _, k := range det.keys {
		if _, ok := ctx.Env.Get(k); ok {
			return true, nil
		}
	}
	return false, nil
}

// Enum order in CloudPlatform.java: NONE, CLOUD_FOUNDRY, HEROKU, SAP,
// NOMAD, KUBERNETES, AZURE_APP_SERVICE. Each isDetected is that
// constant's bytecode.
var cloudPlatforms = map[string]cloudDetect{
	"NONE":          {},
	"CLOUD_FOUNDRY": {keys: []string{"VCAP_APPLICATION", "VCAP_SERVICES"}},
	"HEROKU":        {keys: []string{"DYNO"}},
	"SAP":           {keys: []string{"HC_LANDSCAPE"}},
	"NOMAD":         {keys: []string{"NOMAD_ALLOC_ID"}},
	"KUBERNETES":    {refuse: "isDetected reads the systemEnvironment property source, not Environment.getProperty"},
	"AZURE_APP_SERVICE": {keys: []string{
		"WEBSITE_SITE_NAME",
		"WEBSITE_INSTANCE_ID",
		"WEBSITE_RESOURCE_GROUP",
		"WEBSITE_SKU",
	}, allOf: true},
}

func onDefaultDispatcherServlet(ctx *Context, _ *Guard) (bool, error) {
	names := beanNamesOfType(ctx, dispatcherServletType)
	if names[dispatcherServletName] {
		return false, nil
	}
	if ctx.byName[dispatcherServletName] != nil {
		return false, nil
	}
	return true, nil
}

func onDispatcherServletRegistration(ctx *Context, _ *Guard) (bool, error) {
	if ctx.byName[dispatcherServletName] != nil {
		names := beanNamesOfType(ctx, dispatcherServletType)
		if !names[dispatcherServletName] {
			return false, nil
		}
	}
	regs := beanNamesOfType(ctx, servletRegistrationType)
	has := ctx.byName[servletRegistrationName] != nil
	if len(regs) == 0 {
		return !has, nil
	}
	if regs[servletRegistrationName] || has {
		return false, nil
	}
	return true, nil
}

func beanNamesOfType(ctx *Context, typ string) map[string]bool {
	out := map[string]bool{}
	for _, c := range ctx.OfType(typ) {
		out[c.Name] = true
	}
	return out
}
