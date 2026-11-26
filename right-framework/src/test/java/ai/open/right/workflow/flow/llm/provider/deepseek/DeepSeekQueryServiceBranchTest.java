package ai.open.right.workflow.flow.llm.provider.deepseek;

import ai.open.right.ObjectBuilder;
import ai.open.right.workflow.config.impl.NamesServiceImpl;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStream;
import ai.open.right.workflow.flow.llm.store.history.HistoryStore;
import ai.open.right.workflow.flow.media.impl.MediaInlineServiceImpl;
import ai.open.right.workflow.notify.impl.NotifierServiceImpl;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

public class DeepSeekQueryServiceBranchTest {

    @Test
    public void streamBuildsDeepSeekStreamWithConfiguredDependencies() throws Exception {
        OpenAiRequest request = new OpenAiRequest();
        request.setMessage(Message.build(ObjectBuilder.buildLLMQuery()));
        request.setPrefix("");
        request.setSuffix("");
        request.setStream(true);

        NotifierServiceImpl notifier = ObjectBuilder.buildNotifierManagerWithimplement();
        HistoryStore history = ObjectBuilder.buildMockHistoryWithNothing();
        DeepSeekQueryService service = new DeepSeekQueryService();
        service.setMediaInlineService(new MediaInlineServiceImpl());
        service.setNotifierService(notifier);
        service.setHistoryStore(history);
        service.setNamesService(new NamesServiceImpl());

        OpenAiStream stream = service.stream(null, request);

        Assertions.assertEquals(DeepSeekStream.class, stream.getClass());
        Assertions.assertSame(request, stream.getRequest());
        Assertions.assertSame(notifier, stream.getNotifierService());
        Assertions.assertSame(history, stream.getHistoryStore());
    }
}
