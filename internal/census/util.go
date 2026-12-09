// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package census

import "github.com/marcelocantos/jago/internal/classfile"

type appjarAnnotation = classfile.Annotation

func classNames(desc string) []string { return classfile.DescriptorClasses(desc) }
