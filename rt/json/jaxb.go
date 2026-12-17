// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json

import "strings"

// JAXB annotations on a type Jackson writes as JSON are not interpreted
// here. Jackson applies @XmlElement and @XmlElementWrapper only when a
// JAXB annotation module is registered. The witness records the
// module list and the property names the mapper actually built, and
// those names are what is written.
//
// spring-petclinic-rest's mapper registers no such module (recorded in
// rt/jdbc/testdata/t29record/recorded.json): a getter annotated
// @XmlElement(name = "specialtyList") is written as "specialties", and
// @XmlElementWrapper(name = "specialtyWrap") does not wrap the array.
// Renaming a property from the witness's name, or dropping a name the
// witness recorded, is a different document from the one Jackson wrote.
//
// @XmlElementWrapper, @XmlAttribute, @XmlRootElement and the other JAXB
// annotations are not modelled. A class that carries one stays on Java.

// JAXBModuleRegistered reports whether the witness's module list names
// a Jackson JAXB annotation module. The recorded petclinic list does not.
func JAXBModuleRegistered(modules []string) bool {
	for _, m := range modules {
		if strings.Contains(m, "JaxbAnnotation") || strings.Contains(m, "XmlBindAnnotation") || strings.Contains(m, "JakartaXmlBind") {
			return true
		}
	}
	return false
}

// WitnessNames returns the property names the witness recorded. It does
// not rename them from a JAXB annotation: with or without the module,
// the names Jackson built are already in the dump. A caller that drops
// or renames one is not writing what was recorded.
func WitnessNames(names []string) []string {
	return append([]string(nil), names...)
}
