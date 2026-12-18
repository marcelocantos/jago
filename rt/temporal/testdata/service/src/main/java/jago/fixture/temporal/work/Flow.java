// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.temporal.work;

import io.temporal.workflow.WorkflowInterface;
import io.temporal.workflow.WorkflowMethod;

@WorkflowInterface
public interface Flow {
  @WorkflowMethod(name = "PublicFlow")
  String run(String value);
}
