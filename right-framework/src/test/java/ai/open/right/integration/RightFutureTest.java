package ai.open.right.integration;

import ai.open.right.integration.impl.RightServiceImpl;
import ai.open.right.WorkflowException;
import ai.open.right.integration.RightConfig;
import ai.open.right.context.UserContext;
import ai.open.right.protocol.ProtocolCode;
import org.junit.Test;

public class RightFutureTest {

    @Test(expected = WorkflowException.class)
    public void test() throws Exception {
        RightConfig config = RightConfig.builder()
                .query("query")
                .biz("biz")
                .trace("trace")
                .chat("chat")
                .workflow("workflow")
                .userContext(UserContext.builder().build())
                .timeout(1)
                .build();
        RightServiceImpl.RightTask rightFuture = new RightServiceImpl.RightTask(config, 1);
        Thread.sleep(10);
        try {
            rightFuture.get();
        } catch (WorkflowException exception) {
            org.junit.Assert.assertEquals(ProtocolCode.C502, exception.getCode());
            throw exception;
        }
    }
}
