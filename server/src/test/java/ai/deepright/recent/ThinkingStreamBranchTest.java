package ai.deepright.recent;

import ai.deepright.llm.provider.bigmodel.CustomerBigModelStream;
import ai.deepright.llm.provider.deepseek.CustomerDeepSeekStream;
import ai.deepright.llm.provider.kimi.CustomerKimiStream;
import ai.deepright.llm.provider.minimax.CustomerMiniMaxStream;
import ai.deepright.llm.provider.qwen.CustomerQwenStream;
import ai.deepright.llm.provider.volcengine.CustomerVolcengineStream;
import ai.deepright.llm.provider.xiaomi.CustomerXiaomiStream;
import ai.open.right.context.UserContext;
import ai.open.right.context.RedirectContext;
import ai.open.right.netty.chat.distribute.NettyRequest;
import ai.open.right.protocol.Protocol;
import ai.open.right.workflow.config.NamesService;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.llm.LLMQuery;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.provider.ProviderStream;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.store.history.HistoryStore;
import ai.open.right.workflow.flow.media.MediaInlineService;
import ai.open.right.workflow.notify.NotifierService;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import static org.mockito.Mockito.mock;

/** Covers the common "notify reasoning when response content starts" branches. */
public class ThinkingStreamBranchTest {

    @Test
    public void openAiBasedStreamsNotifyOnlyOnceWhenContentArrives() throws Exception {
        List<Class<?>> classes = List.of(
                CustomerBigModelStream.class,
                CustomerKimiStream.class,
                CustomerQwenStream.class,
                CustomerVolcengineStream.class,
                CustomerXiaomiStream.class
        );
        for (Class<?> type : classes) {
            Object stream = type.getConstructor(ProviderStreamConfig.class).newInstance(config(false));
            invoke(stream, "addReason", Map.of("content", "answer"), false);
            Assertions.assertTrue(notified(stream), type.getSimpleName());
            invoke(stream, "addReason", Map.of("content", "answer-2"), false);
            Assertions.assertTrue(notified(stream), type.getSimpleName());
        }
    }

    @Test
    public void openAiBasedStreamsSkipEmptyContentAndPrintedReasoning() throws Exception {
        List<Class<?>> classes = List.of(
                CustomerBigModelStream.class,
                CustomerKimiStream.class,
                CustomerQwenStream.class,
                CustomerVolcengineStream.class,
                CustomerXiaomiStream.class
        );
        for (Class<?> type : classes) {
            Object emptyContent = type.getConstructor(ProviderStreamConfig.class).newInstance(config(false));
            invoke(emptyContent, "addReason", Map.of(), false);
            Assertions.assertFalse(notified(emptyContent), type.getSimpleName());

            Object printedReason = type.getConstructor(ProviderStreamConfig.class).newInstance(config(true));
            invoke(printedReason, "addReason", Map.of("content", "answer"), false);
            Assertions.assertFalse(notified(printedReason), type.getSimpleName());
        }
    }

    @Test
    public void deepSeekStreamNotifiesOnlyWhenContentIsPresentAndReasonIsHidden() throws Exception {
        CustomerDeepSeekStream stream = new CustomerDeepSeekStream(config(false), 5000);
        invoke(stream, "addReason", Map.of(), false);
        Assertions.assertFalse(notified(stream));
        invoke(stream, "addReason", Map.of("content", "answer"), false);
        Assertions.assertTrue(notified(stream));
        invoke(stream, "addReason", Map.of("content", "answer-2"), false);
        Assertions.assertTrue(notified(stream));

        CustomerDeepSeekStream printedReason = new CustomerDeepSeekStream(config(true), 5000);
        invoke(printedReason, "addReason", Map.of("content", "answer"), false);
        Assertions.assertFalse(notified(printedReason));
    }

    @Test
    public void customerDeepSeekStreamSkipsEmptyContentEvenWhenFinished() throws Exception {
        CustomerDeepSeekStream stream = new CustomerDeepSeekStream(config(false), 5000);
        stream.setReasoning(new StringBuffer("thinking"));
        invoke(stream, "addReason", Map.of(), true);
        Assertions.assertFalse(notified(stream));
    }

    @Test
    public void printReasonPreventsAutomaticNotification() throws Exception {
        CustomerKimiStream stream = (CustomerKimiStream) CustomerKimiStream.class
                .getConstructor(ProviderStreamConfig.class).newInstance(config(true));
        invoke(stream, "addReason", Map.of("content", "answer"), false);
        Assertions.assertFalse(notified(stream));
    }

    @Test
    public void miniMaxStreamUsesContentHookWithTheSameGuards() throws Exception {
        CustomerMiniMaxStream stream = (CustomerMiniMaxStream) CustomerMiniMaxStream.class
                .getConstructor(ProviderStreamConfig.class).newInstance(config(false));
        invoke(stream, "addContent", "", false);
        Assertions.assertFalse(notified(stream));
        invoke(stream, "addContent", "answer", false);
        Assertions.assertTrue(notified(stream));
        invoke(stream, "addContent", "answer-2", false);
        Assertions.assertTrue(notified(stream));
    }

    @Test
    public void miniMaxStreamSkipsNotificationWhenReasoningIsPrinted() throws Exception {
        CustomerMiniMaxStream stream = (CustomerMiniMaxStream) CustomerMiniMaxStream.class
                .getConstructor(ProviderStreamConfig.class).newInstance(config(true));
        invoke(stream, "addContent", "answer", false);
        Assertions.assertFalse(notified(stream));
    }

    private static ProviderStreamConfig<OpenAiRequest> config(boolean printReason) {
        OpenAiRequest request = new OpenAiRequest();
        request.setApi("openai");
        request.setModel("model");
        request.setStream(false);
        request.setPrintReason(printReason);
        request.setPrefix("");
        request.setSuffix("");
        request.setMessage(Message.build(query()));
        return ProviderStreamConfig.<OpenAiRequest>builder()
                .mediaInlineService(mock(MediaInlineService.class))
                .notifierService(mock(NotifierService.class))
                .historyStore(mock(HistoryStore.class))
                .namesService(mock(NamesService.class))
                .request(request)
                .build();
    }

    private static LLMQuery query() {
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
        task.setMetadata(new HashMap<String, Object>());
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
        task.setWorkflow("workflow");
        task.setNotifier("endpoint");
        task.setTrace("trace");
        task.setQuery("query");
        task.setChat("chat");
        task.setBiz("biz");
        task.setProtocol(Protocol.CHAT);
        task.setDeepness(RedirectContext.DEEPNESS);
        return LLMQuery.build(task);
    }

    private static void invoke(Object target, String name, Object... args) throws Exception {
        Class<?>[] types = new Class<?>[args.length];
        for (int i = 0; i < args.length; i++) {
            types[i] = i == 0 && args[i] instanceof String ? String.class :
                    i == 0 ? Map.class : i == 1 ? Boolean.class : args[i].getClass();
        }
        Method method = target.getClass().getDeclaredMethod(name, types);
        method.setAccessible(true);
        method.invoke(target, args);
    }

    private static boolean notified(Object stream) throws Exception {
        Field field = stream.getClass().getDeclaredField("notifyReason");
        field.setAccessible(true);
        return Boolean.TRUE.equals(field.get(stream));
    }
}
