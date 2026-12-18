// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.temporal.work;

import io.temporal.activity.ActivityOptions;
import io.temporal.spring.boot.WorkflowImpl;
import io.temporal.workflow.Workflow;
import java.time.Duration;
import org.slf4j.Logger;

// The activity has a task queue of its own (🎯T40); the workflow, which
// holds to the determinism profile, converts too (🎯T39), and both
// queues move to Go.
@WorkflowImpl(taskQueues = "fixture")
public class FlowImpl implements Flow {
  // Replay-aware: logs once per execution, not again on replay (🎯T39).
  private static final Logger log = Workflow.getLogger(FlowImpl.class);

  @Override
  public String run(String value) {
    log.info("PublicFlow {} on {}", Workflow.getInfo().getWorkflowId(), Workflow.getInfo().getTaskQueue());
    return Workflow.newActivityStub(Tasks.class, ActivityOptions.newBuilder()
        .setTaskQueue("fixture-activities").setStartToCloseTimeout(Duration.ofSeconds(5)).build()).greet(value);
  }
}
