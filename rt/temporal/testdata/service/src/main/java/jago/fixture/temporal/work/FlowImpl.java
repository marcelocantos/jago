// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.temporal.work;

import io.temporal.activity.ActivityOptions;
import io.temporal.spring.boot.WorkflowImpl;
import io.temporal.workflow.Workflow;
import java.time.Duration;

// The activity has a task queue of its own, so its worker can move to Go
// whole (🎯T40) while this workflow stays on Java.
@WorkflowImpl(taskQueues = "fixture")
public class FlowImpl implements Flow {
  @Override
  public String run(String value) {
    return Workflow.newActivityStub(Tasks.class, ActivityOptions.newBuilder()
        .setTaskQueue("fixture-activities").setStartToCloseTimeout(Duration.ofSeconds(5)).build()).greet(value);
  }
}
