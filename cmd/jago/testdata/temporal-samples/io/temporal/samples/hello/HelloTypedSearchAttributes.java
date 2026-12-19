// Modified by jago from temporalio/samples-java HelloTypedSearchAttributes.java at commit
// 016353cc6031f57a1c227013b0961f2d8ec45fbe (Apache License 2.0, see
// LICENSE and NOTICE in this directory): each workflow implementation is
// annotated @io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE),
// and main and the io.temporal.envconfig imports are removed.
package io.temporal.samples.hello;

import io.temporal.activity.ActivityInterface;
import io.temporal.activity.ActivityMethod;
import io.temporal.activity.ActivityOptions;
import io.temporal.client.WorkflowClient;
import io.temporal.client.WorkflowOptions;
import io.temporal.common.SearchAttributeKey;
import io.temporal.serviceclient.WorkflowServiceStubs;
import io.temporal.worker.Worker;
import io.temporal.worker.WorkerFactory;
import io.temporal.workflow.Workflow;
import io.temporal.workflow.WorkflowInterface;
import io.temporal.workflow.WorkflowMethod;
import java.io.IOException;
import java.time.Duration;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.util.Arrays;
import java.util.List;
import java.util.StringJoiner;

/**
 * Sample Temporal workflow that demonstrates setting up, updating, and retrieving workflow search
 * attributes using the typed search attributes API.
 *
 * <p>NOTE: you may need to add these custom search attributes yourself before running the sample.
 * If you are using autosetup image for service, you will need to create the
 * "CustomKeywordListField" search attribute with Temporal cli, for example:
 *
 * <p>temporal operator search-attribute create -name "CustomKeywordListField" -type "KeywordList"
 *
 * <p>If you run your test and don't have some custom SA defined that are used here you would see
 * error like: INVALID_ARGUMENT: Namespace default has no mapping defined for search attribute
 * CustomBoolField when trying to start the workflow execution. In that case use cli to add the
 * needed search attribute with its needed type.
 */
public class HelloTypedSearchAttributes {

  // Define the task queue name
  static final String TASK_QUEUE = "HelloTypedSearchAttributesTaskQueue";

  // Define our workflow unique id
  static final String WORKFLOW_ID = "HelloTypedSearchAttributesWorkflow";

  // Define all our search attributes with appropriate types
  static final SearchAttributeKey<String> CUSTOM_KEYWORD_SA =
      SearchAttributeKey.forKeyword("CustomKeywordField");
  static final SearchAttributeKey<List<String>> CUSTOM_KEYWORD_LIST_SA =
      SearchAttributeKey.forKeywordList("CustomKeywordListField");
  static final SearchAttributeKey<Long> CUSTOM_LONG_SA =
      SearchAttributeKey.forLong("CustomIntField");
  static final SearchAttributeKey<Double> CUSTOM_DOUBLE_SA =
      SearchAttributeKey.forDouble("CustomDoubleField");
  static final SearchAttributeKey<Boolean> CUSTOM_BOOL_SA =
      SearchAttributeKey.forBoolean("CustomBoolField");
  static final SearchAttributeKey<OffsetDateTime> CUSTOM_OFFSET_DATE_TIME_SA =
      SearchAttributeKey.forOffsetDateTime("CustomDatetimeField");
  static final SearchAttributeKey<String> CUSTOM_STRING_SA =
      SearchAttributeKey.forText("CustomStringField");

  /**
   * The Workflow Definition's Interface must contain one method annotated with @WorkflowMethod.
   *
   * <p>Workflow Definitions should not contain any heavyweight computations, non-deterministic
   * code, network calls, database operations, etc. Those things should be handled by the
   * Activities.
   *
   * @see WorkflowInterface
   * @see WorkflowMethod
   */
  @WorkflowInterface
  public interface GreetingWorkflow {

    /**
     * This is the method that is executed when the Workflow Execution is started. The Workflow
     * Execution completes when this method finishes execution.
     */
    @WorkflowMethod
    String getGreeting(String name);
  }

  /**
   * This is the Activity Definition's Interface. Activities are building blocks of any Temporal
   * Workflow and contain any business logic that could perform long running computation, network
   * calls, etc.
   *
   * <p>Annotating Activity Definition methods with @ActivityMethod is optional.
   *
   * @see ActivityInterface
   * @see ActivityMethod
   */
  @ActivityInterface
  public interface GreetingActivities {
    @ActivityMethod
    String composeGreeting(String greeting, List<String> salutations, String name);
  }

  // Define the workflow implementation which implements our getGreeting workflow method.
  @io.temporal.spring.boot.WorkflowImpl(taskQueues = TASK_QUEUE)
  public static class GreetingWorkflowImpl implements GreetingWorkflow {

    /**
     * Define the GreetingActivities stub. Activity stubs implement activity interfaces and proxy
     * calls to it to Temporal activity invocations. Since Temporal activities are reentrant, a
     * single activity stub can be used for multiple activity invocations.
     *
     * <p>In the {@link ActivityOptions} definition the "setStartToCloseTimeout" option sets the
     * maximum time of a single Activity execution attempt. For this example it is set to 2 seconds.
     */
    private final GreetingActivities activities =
        Workflow.newActivityStub(
            GreetingActivities.class,
            ActivityOptions.newBuilder().setStartToCloseTimeout(Duration.ofSeconds(2)).build());

    @Override
    public String getGreeting(String name) {
      // Show how to update typed search attributes inside a workflow. The first parameter shows how
      // to remove a search attribute. The second parameter shows how to update a value.
      Workflow.upsertTypedSearchAttributes(
          CUSTOM_LONG_SA.valueUnset(), CUSTOM_KEYWORD_SA.valueSet("Hello"));
      // Get the search attributes currently set on this workflow
      io.temporal.common.SearchAttributes searchAttributes = Workflow.getTypedSearchAttributes();
      // Get a particular value out of the container using the typed key
      String greeting = searchAttributes.get(CUSTOM_KEYWORD_SA);
      List<String> salutations = searchAttributes.get(CUSTOM_KEYWORD_LIST_SA);
      // This is a blocking call that returns only after the activity has completed.
      return activities.composeGreeting(greeting, salutations, name);
    }
  }

  /**
   * Implementation of our workflow activity interface. It overwrites our defined composeGreeting
   * activity method.
   */
  static class GreetingActivitiesImpl implements GreetingActivities {
    @Override
    public String composeGreeting(String greeting, List<String> salutations, String name) {
      StringJoiner greetingJoiner = new StringJoiner(" ");
      greetingJoiner.add(greeting);
      greetingJoiner.add(name);
      salutations.forEach(s -> greetingJoiner.add(s));

      return greetingJoiner.toString();
    }
  }


  // Generate our example search option
  private static io.temporal.common.SearchAttributes generateTypedSearchAttributes() {
    return io.temporal.common.SearchAttributes.newBuilder()
        .set(CUSTOM_KEYWORD_SA, "keyword")
        .set(CUSTOM_KEYWORD_LIST_SA, Arrays.asList("how", "are", "you", "doing?"))
        .set(CUSTOM_LONG_SA, 1l)
        .set(CUSTOM_DOUBLE_SA, 0.1)
        .set(CUSTOM_BOOL_SA, true)
        .set(CUSTOM_OFFSET_DATE_TIME_SA, OffsetDateTime.now(ZoneOffset.UTC))
        .set(
            CUSTOM_STRING_SA,
            "String field is for text. When query, it will be tokenized for partial match. StringTypeField cannot be used in Order By")
        .build();
  }
}
