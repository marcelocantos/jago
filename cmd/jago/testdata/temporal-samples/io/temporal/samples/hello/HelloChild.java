// Modified by jago from temporalio/samples-java HelloChild.java at commit
// 016353cc6031f57a1c227013b0961f2d8ec45fbe (Apache License 2.0, see
// LICENSE and NOTICE in this directory): each workflow implementation is
// annotated @io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE),
// and main and the io.temporal.envconfig imports are removed.
package io.temporal.samples.hello;

import io.temporal.client.WorkflowClient;
import io.temporal.client.WorkflowOptions;
import io.temporal.serviceclient.WorkflowServiceStubs;
import io.temporal.worker.Worker;
import io.temporal.worker.WorkerFactory;
import io.temporal.workflow.Async;
import io.temporal.workflow.Promise;
import io.temporal.workflow.Workflow;
import io.temporal.workflow.WorkflowInterface;
import io.temporal.workflow.WorkflowMethod;
import java.io.IOException;

/**
 * Sample Temporal Workflow Definition that demonstrates the execution of a Child Workflow. Child
 * workflows allow you to group your Workflow logic into small logical and reusable units that solve
 * a particular problem. They can be typically reused by multiple other Workflows.
 */
public class HelloChild {

  // Define the task queue name
  static final String TASK_QUEUE = "HelloChildTaskQueue";

  // Define the workflow unique id
  static final String WORKFLOW_ID = "HelloChildWorkflow";

  /**
   * Define the parent workflow interface. It must contain one method annotated with @WorkflowMethod
   *
   * @see io.temporal.workflow.WorkflowInterface
   * @see io.temporal.workflow.WorkflowMethod
   */
  @WorkflowInterface
  public interface GreetingWorkflow {

    /**
     * Define the parent workflow method. This method is executed when the workflow is started. The
     * workflow completes when the workflow method finishes execution.
     */
    @WorkflowMethod
    String getGreeting(String name);
  }

  /**
   * Define the child workflow Interface. It must contain one method annotated with @WorkflowMethod
   *
   * @see io.temporal.workflow.WorkflowInterface
   * @see io.temporal.workflow.WorkflowMethod
   */
  @WorkflowInterface
  public interface GreetingChild {

    /**
     * Define the child workflow method. This method is executed when the workflow is started. The
     * workflow completes when the workflow method finishes execution.
     */
    @WorkflowMethod
    String composeGreeting(String greeting, String name);
  }

  // Define the parent workflow implementation. It implements the getGreeting workflow method
  @io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE)
  public static class GreetingWorkflowImpl implements GreetingWorkflow {

    @Override
    public String getGreeting(String name) {
      /*
       * Define the child workflow stub. Since workflows are stateful,
       * a new stub must be created for each child workflow.
       */
      GreetingChild child = Workflow.newChildWorkflowStub(GreetingChild.class);

      // This is a non blocking call that returns immediately.
      // Use child.composeGreeting("Hello", name) to call synchronously.

      /*
       * Invoke the child workflows composeGreeting workflow method.
       * This call is non-blocking and returns immediately returning a {@link io.temporal.workflow.Promise}
       *
       * You can use child.composeGreeting("Hello", name) instead to call the child workflow method synchronously.
       */
      Promise<String> greeting = Async.function(child::composeGreeting, "Hello", name);

      // Wait for the child workflow to complete and return its results
      return greeting.get();
    }
  }

  /**
   * Define the parent workflow implementation. It implements the getGreeting workflow method
   *
   * <p>Note that a workflow implementation must always be public for the Temporal library to be
   * able to create its instances.
   */
  @io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE)
  public static class GreetingChildImpl implements GreetingChild {

    @Override
    public String composeGreeting(String greeting, String name) {
      return greeting + " " + name + "!";
    }
  }

}
