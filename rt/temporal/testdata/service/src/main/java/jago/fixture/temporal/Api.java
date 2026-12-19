// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.temporal;

import io.temporal.client.WorkflowClient;
import io.temporal.client.WorkflowOptions;
import jago.fixture.temporal.work.Flow;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

// GET /start is the client operation (docs/design/temporal.md section 2):
// it starts PublicFlow on the "fixture" task queue and answers with the
// workflow's result.
@RestController
public class Api {
  private final WorkflowClient client;

  public Api(WorkflowClient client) {
    this.client = client;
  }

  @GetMapping("/start")
  public String start(@RequestParam(defaultValue = "fixture-flow") String id, @RequestParam(defaultValue = "sample") String value) {
    Flow flow = client.newWorkflowStub(Flow.class, WorkflowOptions.newBuilder()
        .setTaskQueue("fixture").setWorkflowId(id).build());
    return flow.run(value);
  }
}
