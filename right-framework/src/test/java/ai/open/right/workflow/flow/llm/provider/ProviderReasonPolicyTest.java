package ai.open.right.workflow.flow.llm.provider;

import ai.open.right.ObjectBuilder;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicRequest;
import ai.open.right.workflow.flow.llm.provider.anthropic.AnthropicStream;
import ai.open.right.workflow.flow.llm.provider.bigmodel.BigModelStream;
import ai.open.right.workflow.flow.llm.provider.deepseek.DeepSeekStream;
import ai.open.right.workflow.flow.llm.provider.kimi.KimiStream;
import ai.open.right.workflow.flow.llm.provider.minimax.MiniMaxStream;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStream;
import ai.open.right.workflow.flow.llm.provider.qwen.QwenStream;
import ai.open.right.workflow.flow.llm.provider.volcengine.VolcengineStream;
import ai.open.right.workflow.flow.llm.provider.xiaomi.XiaomiStream;
import org.junit.Assert;
import org.junit.Test;

import java.lang.reflect.Method;

public class ProviderReasonPolicyTest {

    @Test
    public void openAiCompatibleBaseSuppressesReasonAndProviderStreamsFollowRequestFlag() throws Exception {
        Assert.assertFalse(openAiReasonPolicy(OpenAiStream.class, true));
        Assert.assertTrue(openAiReasonPolicy(DeepSeekStream.class, true));
        Assert.assertTrue(openAiReasonPolicy(XiaomiStream.class, true));
        Assert.assertTrue(openAiReasonPolicy(BigModelStream.class, true));
        Assert.assertTrue(openAiReasonPolicy(KimiStream.class, true));
        Assert.assertTrue(openAiReasonPolicy(QwenStream.class, true));
        Assert.assertTrue(openAiReasonPolicy(VolcengineStream.class, true));

        Assert.assertFalse(openAiReasonPolicy(DeepSeekStream.class, false));
        Assert.assertFalse(openAiReasonPolicy(XiaomiStream.class, false));
        Assert.assertFalse(openAiReasonPolicy(BigModelStream.class, false));
        Assert.assertFalse(openAiReasonPolicy(KimiStream.class, false));
        Assert.assertFalse(openAiReasonPolicy(QwenStream.class, false));
        Assert.assertFalse(openAiReasonPolicy(VolcengineStream.class, false));
    }

    @Test
    public void anthropicBaseSuppressesReasonAndMiniMaxFollowsRequestFlag() throws Exception {
        Assert.assertFalse(anthropicReasonPolicy(AnthropicStream.class, true));
        Assert.assertTrue(anthropicReasonPolicy(MiniMaxStream.class, true));
        Assert.assertFalse(anthropicReasonPolicy(MiniMaxStream.class, false));
    }

    @Test
    public void enabledReasonIsAppendedWithoutCountingAsResponse() throws Exception {
        OpenAiStream openAi = openAiStream(OpenAiStream.class, true);
        invokeAddReason(OpenAiStream.class, openAi, java.util.Map.<String, Object>of("reasoning_content", "thought"));
        Assert.assertEquals(0, openAi.getReceived().intValue());
        Assert.assertEquals("", openAi.getContentBuffer().toString());

        OpenAiStream deepSeek = openAiStream(DeepSeekStream.class, true);
        invokeAddReason(OpenAiStream.class, deepSeek, java.util.Map.<String, Object>of("reasoning_content", "thought"));
        Assert.assertEquals(0, deepSeek.getReceived().intValue());
        Assert.assertTrue(deepSeek.getContentBuffer().length() > 0);

        AnthropicStream anthropic = anthropicStream(AnthropicStream.class, true);
        invokeAddReason(AnthropicStream.class, anthropic, java.util.Map.<String, Object>of("thinking", "thought"));
        Assert.assertEquals(0, anthropic.getReceived().intValue());
        Assert.assertEquals("", anthropic.getContentBuffer().toString());

        AnthropicStream miniMax = anthropicStream(MiniMaxStream.class, true);
        invokeAddReason(AnthropicStream.class, miniMax, java.util.Map.<String, Object>of("thinking", "thought"));
        Assert.assertEquals(0, miniMax.getReceived().intValue());
        Assert.assertTrue(miniMax.getContentBuffer().length() > 0);
    }

    private static boolean openAiReasonPolicy(Class<?> type, boolean printReason) throws Exception {
        Method method = OpenAiStream.class.getDeclaredMethod("shouldPrintReason");
        method.setAccessible(true);
        return (Boolean) method.invoke(openAiStream(type, printReason));
    }

    private static boolean anthropicReasonPolicy(Class<?> type, boolean printReason) throws Exception {
        Method method = AnthropicStream.class.getDeclaredMethod("shouldPrintReason");
        method.setAccessible(true);
        return (Boolean) method.invoke(anthropicStream(type, printReason));
    }

    private static OpenAiStream openAiStream(Class<?> type, boolean printReason) throws Exception {
        OpenAiRequest request = new OpenAiRequest();
        request.setMessage(Message.build(ObjectBuilder.buildLLMQuery()));
        request.setPrintReason(printReason);
        ProviderStreamConfig<OpenAiRequest> config = ProviderStreamConfig.<OpenAiRequest>builder()
                .request(request)
                .notifierService(ObjectBuilder.buildNotifierManagerWithimplement())
                .providerReason(ObjectBuilder.getProviderReason())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .historyStore(ObjectBuilder.buildMockHistoryWithNothing())
                .namesService(ObjectBuilder.buildNamesService())
                .build();
        if (type == OpenAiStream.class) return new OpenAiStream(config);
        if (type == DeepSeekStream.class) return new DeepSeekStream(config);
        if (type == XiaomiStream.class) return new XiaomiStream(config);
        if (type == BigModelStream.class) return new BigModelStream(config);
        if (type == KimiStream.class) return new KimiStream(config);
        if (type == QwenStream.class) return new QwenStream(config);
        if (type == VolcengineStream.class) return new VolcengineStream(config);
        throw new IllegalArgumentException("Unsupported OpenAI stream type: " + type);
    }

    private static AnthropicStream anthropicStream(Class<?> type, boolean printReason) throws Exception {
        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(Message.build(ObjectBuilder.buildLLMQuery()));
        request.setPrintReason(printReason);
        ProviderStreamConfig<AnthropicRequest> config = ProviderStreamConfig.<AnthropicRequest>builder()
                .request(request)
                .notifierService(ObjectBuilder.buildNotifierManagerWithimplement())
                .providerReason(ObjectBuilder.getProviderReason())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .historyStore(ObjectBuilder.buildMockHistoryWithNothing())
                .namesService(ObjectBuilder.buildNamesService())
                .build();
        if (type == AnthropicStream.class) return new AnthropicStream(config);
        if (type == MiniMaxStream.class) return new MiniMaxStream(config);
        throw new IllegalArgumentException("Unsupported Anthropic stream type: " + type);
    }

    private static void invokeAddReason(Class<?> declaringClass, Object stream, java.util.Map<String, Object> message) throws Exception {
        Method method = declaringClass.getDeclaredMethod("addReason", java.util.Map.class, Boolean.class);
        method.setAccessible(true);
        method.invoke(stream, message, false);
    }
}
