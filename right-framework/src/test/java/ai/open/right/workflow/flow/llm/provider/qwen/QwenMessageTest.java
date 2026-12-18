package ai.open.right.workflow.flow.llm.provider.qwen;

import ai.open.right.ObjectBuilder;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRouter;
import ai.open.right.workflow.flow.llm.store.history.History;
import org.junit.Assert;
import org.junit.Test;

import java.util.Arrays;
import java.util.Collections;

public class QwenMessageTest {

    @Test
    public void test() throws Exception {
        OpenAiRequest req = new OpenAiRequest();
        Message message = Message.build(ObjectBuilder.buildLLMQuery());
        message.setQuery("MY QUERY");
        req.setResponseFormat(Collections.singletonMap("Hello", "World"));
        req.setFrequencyPenalty(2.0);
        req.setContainHistories(false);
        req.setModel("qwen-plus");
        req.setTemperature(0.3D);
        req.setPrompt("Prompt");
        req.setMessage(message);
        req.setTokenBuffer(10);
        req.setTokenFirst(20);
        req.setHistories(10);
        req.setStream(false);
        History his = new History();
        his.setCreated(0L);
        his.setContent("Content");
        his.setRole(History.ROLE_ASSISTANT);
        his.setType(History.TYPE_ANSWER);
        message.addHistories(Arrays.asList(his));
        OpenAiRouter.OpenAiMessage qwenMessage = new OpenAiRouter.OpenAiMessage(req);
        Assert.assertEquals("World", qwenMessage.getResponseFormat().get("Hello"));
        Assert.assertEquals(qwenMessage.getFrequencyPenalty(), Double.valueOf(2.0D));
        Assert.assertEquals(qwenMessage.getTemperature(), Double.valueOf(0.3D));
        Assert.assertEquals(qwenMessage.getStream(), false);
        Assert.assertEquals(qwenMessage.getModel(), "qwen-plus");
        Assert.assertEquals(4, qwenMessage.getMessages().size());
        Assert.assertEquals("", qwenMessage.getMessages().get(0).getContent());
        Assert.assertEquals("user", qwenMessage.getMessages().get(0).getRole());
        Assert.assertEquals("Content", qwenMessage.getMessages().get(1).getContent());
        Assert.assertEquals("assistant", qwenMessage.getMessages().get(1).getRole());
        Assert.assertEquals("Prompt", qwenMessage.getMessages().get(2).getContent());
        Assert.assertEquals("system", qwenMessage.getMessages().get(2).getRole());
        Assert.assertEquals("MY QUERY", qwenMessage.getMessages().get(3).getContent());
        Assert.assertEquals("user", qwenMessage.getMessages().get(3).getRole());
    }
}
