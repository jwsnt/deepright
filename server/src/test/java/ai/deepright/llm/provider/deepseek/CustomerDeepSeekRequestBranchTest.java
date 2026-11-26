package ai.deepright.llm.provider.deepseek;

import ai.deepright.complex.ComplexityMode;
import ai.open.right.context.RedirectContext;
import ai.open.right.context.UserContext;
import ai.open.right.netty.chat.distribute.NettyRequest;
import ai.open.right.protocol.Protocol;
import ai.open.right.workflow.flow.llm.LLMQuery;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.config.LLMConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.util.HashMap;
import java.util.Map;

public class CustomerDeepSeekRequestBranchTest {

    @Test
    public void mainWorkflowEnablesWebSearchAndDeepThinking() throws Exception {
        OpenAiRequest request = request("main", "main");
        request.getMessage().putMetadata("complexity", ComplexityMode.DEEP_THINKING);

        CustomerDeepSeekRequestService service = new CustomerDeepSeekRequestService();
        service.extra(request, new LLMConfig(), request.getMessage());

        Assertions.assertEquals(2, request.getFunCalls().size());
        Assertions.assertEquals("high", request.getExtraBody().get("reasoning_effort"));
        Assertions.assertEquals("enabled", ((java.util.Map<?, ?>) request.getExtraBody().get("thinking")).get("type"));
    }

    @Test
    public void mainWorkflowUsesMaxEffortForTaskPlanning() throws Exception {
        OpenAiRequest request = request("main", "main");
        request.getMessage().putMetadata("complexity", ComplexityMode.TASK_PLANNING);

        CustomerDeepSeekRequestService service = new CustomerDeepSeekRequestService();
        service.extra(request, new LLMConfig(), request.getMessage());

        Assertions.assertEquals("max", request.getExtraBody().get("reasoning_effort"));
        Assertions.assertEquals(2, request.getFunCalls().size());
    }

    @Test
    public void existingExtraBodyIsUpdatedInsteadOfReplaced() throws Exception {
        OpenAiRequest request = request("main", "main");
        request.getMessage().putMetadata("complexity", ComplexityMode.DEEP_THINKING);
        request.setExtraBody(new HashMap<>(Map.of("existing", "value")));

        CustomerDeepSeekRequestService service = new CustomerDeepSeekRequestService();
        service.extra(request, new LLMConfig(), request.getMessage());

        Assertions.assertEquals("value", request.getExtraBody().get("existing"));
        Assertions.assertEquals("high", request.getExtraBody().get("reasoning_effort"));
    }

    @Test
    public void nonMainFastReplyDoesNotEnableSearchOrThinking() throws Exception {
        OpenAiRequest request = request("sub", "main");
        request.getMessage().putMetadata("complexity", ComplexityMode.FAST_REPLY);

        CustomerDeepSeekRequestService service = new CustomerDeepSeekRequestService();
        service.extra(request, new LLMConfig(), request.getMessage());

        Assertions.assertNull(request.getFunCalls());
        Assertions.assertNull(request.getExtraBody());
    }

    private static OpenAiRequest request(String workflow, String biz) {
        NettyRequest task = new NettyRequest() {
            @Override
            public void checkClosed() {
            }

            @Override
            public Boolean isClosed() {
                return false;
            }

            @Override
            public void close() {
            }
        };
        task.setMetadata(new HashMap<>());
        task.setCreated(System.currentTimeMillis());
        task.setUserContext(UserContext.builder()
                .language(UserContext.UNKNOWN)
                .device(UserContext.UNKNOWN)
                .region(UserContext.UNKNOWN)
                .system(UserContext.UNKNOWN)
                .model(UserContext.UNKNOWN)
                .token(UserContext.UNKNOWN)
                .brand(UserContext.UNKNOWN)
                .build());
        task.setConversation("conversation");
        task.setUpstream("upstream");
        task.setWorkflow(workflow);
        task.setNotifier("endpoint");
        task.setTrace("trace");
        task.setQuery("query");
        task.setOriginal("query");
        task.setChat("chat");
        task.setBiz(biz);
        task.setProtocol(Protocol.CHAT);
        task.setDeepness(RedirectContext.DEEPNESS);
        OpenAiRequest request = new OpenAiRequest();
        request.setMessage(Message.build(LLMQuery.build(task)));
        request.setMetadata(new HashMap<>());
        return request;
    }
}
