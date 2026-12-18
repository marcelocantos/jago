// Modified by jago from temporalio/samples-java HelloQuery.java at commit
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
import io.temporal.workflow.QueryMethod;
import io.temporal.workflow.Workflow;
import io.temporal.workflow.WorkflowInterface;
import io.temporal.workflow.WorkflowMethod;
import java.io.IOException;
import java.time.Duration;

/** Sample Temporal Workflow Definition that demonstrates how to Query a Workflow. */
public class HelloQuery {

  // Define the task queue name
  static final String TASK_QUEUE = "HelloQueryTaskQueue";

  // Define our workflow unique id
  static final String WORKFLOW_ID = "HelloQueryWorkflow";

  /**
   * The Workflow Definition's Interface must contain one method annotated with @WorkflowMethod.
   *
   * <p>Workflow Definitions should not contain any heavyweight computations, non-deterministic
   * code, network calls, database operations, etc. Those things should be handled by the
   * Activities.
   *
   * @see io.temporal.workflow.WorkflowInterface
   * @see io.temporal.workflow.WorkflowMethod
   */
  @WorkflowInterface
  public interface GreetingWorkflow {

    @WorkflowMethod
    void createGreeting(String name);

    // Workflow query method. Used to return our greeting as a query value
    @QueryMethod
    String queryGreeting();
  }

  // Define the workflow implementation which implements our createGreeting and
  // queryGreeting workflow methods.
  @io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE)
  public static class GreetingWorkflowImpl implements GreetingWorkflow {

    private String greeting;

    @Override
    public void createGreeting(String name) {
      // We set the value of greeting to "Hello" first.
      greeting = "Hello " + name + "!";
      /*
       * Note that our createGreeting workflow method has return type of void.
       * It only sets the greeting and does not return it.
       *
       * Also note that inside a workflow method you should always
       * use Workflow.sleep or Workflow.currentTimeMillis rather than the
       * equivalent standard Java ones.
       */
      Workflow.sleep(Duration.ofSeconds(2));

      // after two seconds we change the value of our greeting to "Bye"
      greeting = "Bye " + name + "!";
    }

    // our workflow query method returns the greeting
    @Override
    public String queryGreeting() {
      return greeting;
    }
  }

}
