// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

// entryProperty says why a family's providers stay refused because a
// property registers its entry points by name (catalog
// entry_properties), or "". Such an entry runs application code no
// annotation announces, so no operation accounts for it. Every key
// under the prefix is read from the reference configuration, as
// Spring's binder sees it: the command line, the environment, system
// properties, SPRING_APPLICATION_JSON and files inside and outside the
// jar. With no reference given nothing is decided: the prefix is
// recorded for the run's configuration gap, which names it.
func (c *registrationChannels) entryProperty(family string) string {
	for _, prefix := range c.cat.EntryProperties[family] {
		d, keys := c.ix.EntryKeys(prefix, family)
		switch {
		case d.Decided && len(keys) != 0:
			return keys[0] + " (in the reference configuration)"
		case !d.Decided && c.ix.Reference != nil:
			return d.Why
		}
	}
	return ""
}
