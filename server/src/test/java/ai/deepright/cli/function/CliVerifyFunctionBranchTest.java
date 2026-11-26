package ai.deepright.cli.function;

import ai.open.right.workflow.flow.WorkflowTask;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.util.Collections;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

public class CliVerifyFunctionBranchTest {

    @Test
    public void buildPushExistsPreservesNetworkAndFileUrlsAndPrefixesPlainPaths() throws Exception {
        WorkflowTask task = mock(WorkflowTask.class);
        when(task.getMetadata()).thenReturn(Collections.emptyMap());
        CliVerifyFunction.VerifierCallable callable = CliVerifyFunction.VerifierCallable.builder()
                .workTask(task)
                .build();

        String network = callable.buildPushExists(task, "https://example.test/a", "YES", "NO");
        String fileUrl = callable.buildPushExists(task, "file:///tmp/a", "YES", "NO");
        String plainPath = callable.buildPushExists(task, "tmp/a", "YES", "NO");

        Assertions.assertTrue(network.contains("'https://example.test/a'"));
        Assertions.assertTrue(fileUrl.contains("'file:///tmp/a'"));
        Assertions.assertTrue(plainPath.contains("'file:///tmp/a'"));
    }
}
