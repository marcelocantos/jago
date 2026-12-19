// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0
package jago.fixture.temporal.work;

import io.temporal.spring.boot.ActivityImpl;
import org.springframework.stereotype.Component;

@Component
@ActivityImpl(taskQueues = "fixture-activities")
public class TasksImpl implements Tasks {
  @Override
  public String greet(String value) {
    return "hello " + value;
  }
}
