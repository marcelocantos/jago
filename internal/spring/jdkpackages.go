// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

// jdk21Javax is every javax package with a class in Temurin 21.0.13.1's
// runtime image (jimage list lib/modules), exactly: a class in one of
// these packages is the JDK's on the reference Java (ReferenceJavaVersion).
// A javax package not listed, javax.xml.rpc or javax.security.auth.message
// say, is not, whatever its prefix.
var jdk21Javax = map[string]bool{
	"javax/accessibility":            true,
	"javax/annotation/processing":    true,
	"javax/crypto":                   true,
	"javax/crypto/interfaces":        true,
	"javax/crypto/spec":              true,
	"javax/imageio":                  true,
	"javax/imageio/event":            true,
	"javax/imageio/metadata":         true,
	"javax/imageio/plugins/bmp":      true,
	"javax/imageio/plugins/jpeg":     true,
	"javax/imageio/plugins/tiff":     true,
	"javax/imageio/spi":              true,
	"javax/imageio/stream":           true,
	"javax/lang/model":               true,
	"javax/lang/model/element":       true,
	"javax/lang/model/type":          true,
	"javax/lang/model/util":          true,
	"javax/management":               true,
	"javax/management/loading":       true,
	"javax/management/modelmbean":    true,
	"javax/management/monitor":       true,
	"javax/management/openmbean":     true,
	"javax/management/relation":      true,
	"javax/management/remote":        true,
	"javax/management/remote/rmi":    true,
	"javax/management/timer":         true,
	"javax/naming":                   true,
	"javax/naming/directory":         true,
	"javax/naming/event":             true,
	"javax/naming/ldap":              true,
	"javax/naming/ldap/spi":          true,
	"javax/naming/spi":               true,
	"javax/net":                      true,
	"javax/net/ssl":                  true,
	"javax/print":                    true,
	"javax/print/attribute":          true,
	"javax/print/attribute/standard": true,
	"javax/print/event":              true,
	"javax/rmi/ssl":                  true,
	"javax/script":                   true,
	"javax/security/auth":            true,
	"javax/security/auth/callback":   true,
	"javax/security/auth/kerberos":   true,
	"javax/security/auth/login":      true,
	"javax/security/auth/spi":        true,
	"javax/security/auth/x500":       true,
	"javax/security/cert":            true,
	"javax/security/sasl":            true,
	"javax/smartcardio":              true,
	"javax/sound/midi":               true,
	"javax/sound/midi/spi":           true,
	"javax/sound/sampled":            true,
	"javax/sound/sampled/spi":        true,
	"javax/sql":                      true,
	"javax/sql/rowset":               true,
	"javax/sql/rowset/serial":        true,
	"javax/sql/rowset/spi":           true,
	"javax/swing":                    true,
	"javax/swing/border":             true,
	"javax/swing/colorchooser":       true,
	"javax/swing/event":              true,
	"javax/swing/filechooser":        true,
	"javax/swing/plaf":               true,
	"javax/swing/plaf/basic":         true,
	"javax/swing/plaf/metal":         true,
	"javax/swing/plaf/multi":         true,
	"javax/swing/plaf/nimbus":        true,
	"javax/swing/plaf/synth":         true,
	"javax/swing/table":              true,
	"javax/swing/text":               true,
	"javax/swing/text/html":          true,
	"javax/swing/text/html/parser":   true,
	"javax/swing/text/rtf":           true,
	"javax/swing/tree":               true,
	"javax/swing/undo":               true,
	"javax/tools":                    true,
	"javax/transaction/xa":           true,
	"javax/xml":                      true,
	"javax/xml/catalog":              true,
	"javax/xml/crypto":               true,
	"javax/xml/crypto/dom":           true,
	"javax/xml/crypto/dsig":          true,
	"javax/xml/crypto/dsig/dom":      true,
	"javax/xml/crypto/dsig/keyinfo":  true,
	"javax/xml/crypto/dsig/spec":     true,
	"javax/xml/datatype":             true,
	"javax/xml/namespace":            true,
	"javax/xml/parsers":              true,
	"javax/xml/stream":               true,
	"javax/xml/stream/events":        true,
	"javax/xml/stream/util":          true,
	"javax/xml/transform":            true,
	"javax/xml/transform/dom":        true,
	"javax/xml/transform/sax":        true,
	"javax/xml/transform/stax":       true,
	"javax/xml/transform/stream":     true,
	"javax/xml/validation":           true,
	"javax/xml/xpath":                true,
}

// jdk8RemovedJavax is every javax package with a class in Corretto
// 1.8.0_312's jre/lib jars that Java 21 no longer has. A Boot 2
// application may run on Java 8, so their absence is the runtime's.
var jdk8RemovedJavax = map[string]bool{
	"javax/activation":                   true,
	"javax/activity":                     true,
	"javax/annotation":                   true,
	"javax/jws":                          true,
	"javax/jws/soap":                     true,
	"javax/rmi":                          true,
	"javax/rmi/CORBA":                    true,
	"javax/transaction":                  true,
	"javax/xml/bind":                     true,
	"javax/xml/bind/annotation":          true,
	"javax/xml/bind/annotation/adapters": true,
	"javax/xml/bind/attachment":          true,
	"javax/xml/bind/helpers":             true,
	"javax/xml/bind/util":                true,
	"javax/xml/soap":                     true,
	"javax/xml/ws":                       true,
	"javax/xml/ws/handler":               true,
	"javax/xml/ws/handler/soap":          true,
	"javax/xml/ws/http":                  true,
	"javax/xml/ws/soap":                  true,
	"javax/xml/ws/spi":                   true,
	"javax/xml/ws/spi/http":              true,
	"javax/xml/ws/wsaddressing":          true,
}

// javaxPackage is a class name's package, or "" outside javax.
func javaxPackage(n string) string {
	i := len(n) - 1
	for i >= 0 && n[i] != '/' {
		i--
	}
	if i < 0 || len(n) < 6 || n[:6] != "javax/" {
		return ""
	}
	return n[:i]
}
