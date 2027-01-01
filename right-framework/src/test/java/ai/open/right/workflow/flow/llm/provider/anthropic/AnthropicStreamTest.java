package ai.open.right.workflow.flow.llm.provider.anthropic;

import ai.open.right.ObjectBuilder;
import ai.open.right.TakeoverException;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.llm.Message;
import ai.open.right.workflow.flow.llm.MessageDelegate;
import ai.open.right.workflow.flow.llm.provider.ProviderReader;
import ai.open.right.workflow.flow.llm.provider.ProviderRequest;
import ai.open.right.workflow.flow.llm.signal.SignalExecutor;
import ai.open.right.workflow.flow.llm.signal.SignalStream;
import ai.open.right.workflow.flow.llm.store.Dimension;
import ai.open.right.workflow.flow.llm.store.history.HistoryStore;
import ai.open.right.workflow.flow.llm.token.TokenData;
import ai.open.right.workflow.flow.llm.token.TokenStatistic;
import ai.open.right.workflow.flow.track.TrackFunCallService;
import ai.open.right.workflow.notify.Notifier;
import ai.open.right.workflow.notify.impl.NotifierServiceImpl;
import org.apache.commons.io.FileUtils;
import org.apache.commons.io.IOUtils;
import org.apache.commons.io.comparator.NameFileComparator;
import org.easymock.EasyMock;
import org.junit.Assert;
import org.junit.Test;
import org.springframework.util.ResourceUtils;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.atomic.AtomicInteger;

import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
public class AnthropicStreamTest {

    @Test
    public void testCallback() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildNotifierManagerWithimplement();
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        c.appendRequest(EasyMock.anyString());
        EasyMock.expectLastCall().anyTimes();
        c.appendResponse(EasyMock.anyString());
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(true).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        String content = IOUtils.toString(ResourceUtils.getURL("classpath:Anthropic_response_atonce.json").openStream(), StandardCharsets.UTF_8);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }

            @Override
            protected Boolean atonce(String message) throws Exception {
                Assert.assertEquals(content, message);
                return true;
            }

            @Override
            protected void afterAtOnce() throws Exception {
            }
        };
        stream.callback(content);
    }

    @Test
    public void testCallbackWithDone() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildNotifierManagerWithimplement();
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        c.appendRequest(EasyMock.anyString());
        EasyMock.expectLastCall().anyTimes();
        c.appendResponse(EasyMock.anyString());
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(true).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }

            @Override
            protected Boolean atonce(String message) throws Exception {
                Assert.fail();
                return true;
            }

            @Override
            protected void afterAtOnce() throws Exception {
            }
        };
        stream.callback(ProviderReader.DONE);
    }

    @Test
    public void testAtOnce() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildNotifierManagerWithimplement();
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(true).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        String content = IOUtils.toString(ResourceUtils.getURL("classpath:Anthropic_response_atonce.json").openStream(), StandardCharsets.UTF_8);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(new TokenStatistic() {

            @Override
            public void stat(ProviderRequest providerRequest, TokenData tokenData) throws Exception {
                Assert.assertEquals(Integer.valueOf(1342), tokenData.getTotal());
                Assert.assertEquals(Integer.valueOf(0), tokenData.getCache());
            }

            @Override
            public List<TokenData> readAll(Dimension dimension, List<String> model) throws Exception {
                return List.of();
            }

            @Override
            public List<TokenData> readAll(Dimension dimension) throws Exception {
                return List.of();
            }

            @Override
            public TokenData read(Dimension dimension, String model) throws Exception {
                return null;
            }

            @Override
            public TokenData read(Dimension dimension) throws Exception {
                return null;
            }

            @Override
            public Set<String> models() throws Exception {
                return Set.of();
            }
        })
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }
        };
        stream.atonce(content);
        String response = stream.getContentBuffer().toString();
        Assert.assertTrue(response.startsWith("有问题的代码：\n"));
        Assert.assertTrue(response.endsWith("[FINISH]"));
        EasyMock.verify(s, c);
    }

    @Test
    public void testAtOnceAndReasonFalse() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildNotifierManagerWithimplement();
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(false).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        String content = IOUtils.toString(ResourceUtils.getURL("classpath:Anthropic_response_atonce.json").openStream(), StandardCharsets.UTF_8);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }
        };
        stream.atonce(content);
        Assert.assertEquals("有问题的代码：\n" +
                "```java\n" +
                "package ai.open.right;\n" +
                "\n" +
                "import org.springframework.boot.SpringApplication;\n" +
                "import org.springframework.boot.autoconfigure.SpringBootApplication;\n" +
                "import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;\n" +
                "import org.springframework.context.annotation.PropertySource;\n" +
                "import org.springframework.scheduling.annotation.EnableAsync;\n" +
                "import org.springframework.scheduling.annotation.EnableScheduling;\n" +
                "\n" +
                "@PropertySource(\"classpath:application.properties\")\n" +
                "@EnableAsync(proxyTargetClass = true)\n" +
                "@SpringBootApplication(exclude = {\n" +
                "        DataSourceAutoConfiguration.class\n" +
                "})\n" +
                "public class MainApplication {\n" +
                "\n" +
                "    public static void main(String[] args) throws Exception {\n" +
                "        SpringApplication.run(MainApplication.class, args);\n" +
                "    }\n" +
                "}\n" +
                "```\n" +
                "\n" +
                "需要修改的问题：\n" +
                "1. **移除多余的`@PropertySource`注解**：Spring Boot 自动加载 `src/main/resources` 下的 `application.properties`，无需显式使用 `@PropertySource`，除非有特殊配置文件路径需求。\n" +
                "2. **简化`@EnableAsync`注解**：设置 `proxyTargetClass = true` 会强制使用 CGLIB 代理，这可能增加复杂性。除非业务需要，否则建议移除该参数或设置为 `false`，以保持默认的 JDK 动态代理行为。\n" +
                "3. **改进异常处理**：从 `main` 方法中移除 `throws Exception`，改用 `try-catch` 捕获具体异常（如 `IllegalStateException`），并记录日志或返回错误码，提升启动健壮性。\n" +
                "4. **验证数据源排除的必要性**：排除 `DataSourceAutoConfiguration` 可能导致依赖数据源的组件无法初始化，请确保项目中无数据库依赖，或通过配置文件正确禁用自动配置。\n" +
                "5. **添加日志记录**：建议在 `main` 方法中初始化日志（如使用 SLF4J），以监控启动过程，便于排查问题。\n" +
                "6. **检查依赖冲突**：确保 `@EnableScheduling` 和 `@EnableAsync` 不会与 Spring Boot 的自动配置产生冲突（如重复启用调度器）。\n" +
                "\n" +
                "[FINISH]", stream.getContentBuffer().toString());
        EasyMock.verify(s, c);
    }

    @Test
    public void testStream() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildNotifierManagerWithimplement();
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(true).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(new TokenStatistic() {

            @Override
            public void stat(ProviderRequest providerRequest, TokenData tokenData) throws Exception {
                Assert.assertEquals(Integer.valueOf(2099), tokenData.getTotal());
                Assert.assertEquals(Integer.valueOf(0), tokenData.getCache());
            }

            @Override
            public List<TokenData> readAll(Dimension dimension, List<String> model) throws Exception {
                return List.of();
            }

            @Override
            public List<TokenData> readAll(Dimension dimension) throws Exception {
                return List.of();
            }

            @Override
            public TokenData read(Dimension dimension, String model) throws Exception {
                return null;
            }

            @Override
            public TokenData read(Dimension dimension) throws Exception {
                return null;
            }

            @Override
            public Set<String> models() throws Exception {
                return Set.of();
            }
        })
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }
        };
        File rootDir = new File(ResourceUtils.getURL("classpath:Anthropic_response_stream").getFile());
        File[] dirs = rootDir.listFiles();
        Arrays.sort(dirs, NameFileComparator.NAME_COMPARATOR); // 名字升序排列
        for (File dir : dirs) {
            stream.stream(FileUtils.readFileToString(dir, "UTF-8"));
        }
        String response = stream.getContentBuffer().toString();
        Assert.assertTrue(response.startsWith("```java\n"));
        Assert.assertTrue(response.endsWith("[FINISH]"));
    }

    @Test
    public void testStreamWithOutReason() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildNotifierManagerWithimplement();
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(false).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(new TokenStatistic() {

            @Override
            public void stat(ProviderRequest providerRequest, TokenData tokenData) throws Exception {
                Assert.assertEquals(Integer.valueOf(2099), tokenData.getTotal());
                Assert.assertEquals(Integer.valueOf(0), tokenData.getCache());
            }

            @Override
            public List<TokenData> readAll(Dimension dimension, List<String> model) throws Exception {
                return List.of();
            }

            @Override
            public List<TokenData> readAll(Dimension dimension) throws Exception {
                return List.of();
            }

            @Override
            public TokenData read(Dimension dimension, String model) throws Exception {
                return null;
            }

            @Override
            public TokenData read(Dimension dimension) throws Exception {
                return null;
            }

            @Override
            public Set<String> models() throws Exception {
                return Set.of();
            }
        })
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }
        };
        File rootDir = new File(ResourceUtils.getURL("classpath:Anthropic_response_stream").getFile());
        File[] dirs = rootDir.listFiles();
        Arrays.sort(dirs, NameFileComparator.NAME_COMPARATOR); // 名字升序排列
        for (File dir : dirs) {
            stream.stream(FileUtils.readFileToString(dir, "UTF-8"));
        }
        Assert.assertEquals("```java\n" +
                "package ai.open.right;\n" +
                "\n" +
                "import org.springframework.boot.SpringApplication;\n" +
                "import org.springframework.boot.autoconfigure.SpringBootApplication;\n" +
                "import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;\n" +
                "import org.springframework.context.annotation.PropertySource;\n" +
                "import org.springframework.scheduling.annotation.EnableAsync;\n" +
                "import org.springframework.scheduling.annotation.EnableScheduling;\n" +
                "\n" +
                "@PropertySource(\"classpath:application.properties\")\n" +
                "@EnableAsync(proxyTargetClass = true)\n" +
                "@SpringBootApplication(exclude = {\n" +
                "        DataSourceAutoConfiguration.class\n" +
                "})\n" +
                "public class MainApplication {\n" +
                "\n" +
                "    public static void main(String[] args) throws Exception {\n" +
                "        SpringApplication.run(MainApplication.class, args);\n" +
                "    }\n" +
                "}\n" +
                "```\n" +
                "\n" +
                "问题描述：\n" +
                "1. **异常处理不当**：main 方法声明了 `throws Exception`，这会抛出通用异常，不利于错误定位和维护。应该捕获具体异常并处理，例如使用 try-catch 块记录日志或显示错误信息。\n" +
                "2. **冗余注解配置**：`@EnableAsync(proxyTargetClass = true)` 中的 `proxyTargetClass = true` 是默认值，可以简化为 `@EnableAsync`，以减少冗余代码。\n" +
                "3. **未使用的导入**：导入了 `org.springframework.scheduling.annotation.EnableScheduling`，但未在类上使用该注解。建议删除未使用的导入，以保持代码整洁。\n" +
                "4. **代码风格可优化**：尽管代码格式基本正确，但为了提高可读性，可以考虑在注解和括号周围添加适当的空格，例如 `@EnableAsync` 和 `@SpringBootApplication` 之间保持一致缩进。\n" +
                "[FINISH]", stream.getContentBuffer().toString());
    }

    @Test
    public void testFunCallAtOnce() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildActualNotifierManagerWithWriteBackContent("OK");
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        EasyMock.expect(c.getFunCallHeritage()).andReturn(false).anyTimes();
        EasyMock.expect(c.getModel()).andReturn("HELLO").anyTimes();
        EasyMock.expect(c.getApi()).andReturn("WORLD").anyTimes();
        EasyMock.expect(c.getFunCallTimeout()).andReturn(5000).anyTimes();
        EasyMock.expect(c.getMetadata()).andReturn(null).anyTimes();
        EasyMock.expect(c.getStoreFunCall()).andReturn(false).anyTimes();
        EasyMock.expect(c.isTakeover("Workflow_funcall_workflow__materials")).andReturn(false).anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(true).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        String content = IOUtils.toString(ResourceUtils.getURL("classpath:Anthropic_response_funcall_atonce.json").openStream(), StandardCharsets.UTF_8);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }

            @Override
            protected void notifySegment() throws Exception {

            }
        };
        stream.atonce(content);
        Assert.assertEquals("我来帮您查询第10周可以烹饪的食材和烹饪方法。\nOK", stream.getContentBuffer().toString());
        Assert.assertEquals(Integer.valueOf(1), Integer.valueOf(stream.getProviderFunRequests().size()));
        Assert.assertEquals("call_function_ifybzsyc7ss5_1", stream.getProviderFunRequests().getFirst().getId());
        Assert.assertEquals("Workflow_funcall_workflow__materials", stream.getProviderFunRequests().getFirst().getName());
        Assert.assertEquals("{\"week\":10}", JsonUtils.write(stream.getProviderFunRequests().getFirst().getArgs()));
        Assert.assertEquals("{\"type\":\"tool_use\",\"id\":\"call_function_ifybzsyc7ss5_1\",\"name\":\"Workflow_funcall_workflow__materials\",\"input\":{\"week\":10}}", JsonUtils.write(stream.getProviderFunRequests().getFirst().getRefer()));
    }

    @Test
    public void testFunCallStream() throws Exception {
        NotifierServiceImpl r = ObjectBuilder.buildActualNotifierManagerWithWriteBackContent("OK");
        SignalStream s = EasyMock.createMock(SignalStream.class);
        HistoryStore h = ObjectBuilder.buildMockHistoryWithStore();
        AnthropicRequest c = EasyMock.createMock(AnthropicRequest.class);
        EasyMock.expect(c.getAllowedEmpty()).andReturn(false).anyTimes();
        EasyMock.expect(c.getFunCallHeritage()).andReturn(false).anyTimes();
        EasyMock.expect(c.getModel()).andReturn("HELLO").anyTimes();
        EasyMock.expect(c.getApi()).andReturn("WORLD").anyTimes();
        EasyMock.expect(c.getFunCallTimeout()).andReturn(5000).anyTimes();
        EasyMock.expect(c.getMetadata()).andReturn(null).anyTimes();
        EasyMock.expect(c.getStoreFunCall()).andReturn(false).anyTimes();
        EasyMock.expect(c.isTakeover("Workflow_funcall_workflow__materials")).andReturn(false).anyTimes();
        EasyMock.expect(c.getPrintReason()).andReturn(true).anyTimes();
        EasyMock.expect(c.getScene()).andReturn("WORKFLOW").anyTimes();
        s.signal(EasyMock.anyObject(SignalExecutor.class), EasyMock.anyObject(Message.class));
        EasyMock.expectLastCall().anyTimes();
        EasyMock.expect(c.getQuery4History()).andReturn("UNKNOWN").anyTimes();
        EasyMock.expect(c.getRepositories()).andReturn(Arrays.asList("UNKNOWN")).anyTimes();
        EasyMock.expect(c.getExpired()).andReturn(1000).anyTimes();
        EasyMock.expect(c.isWriteable()).andReturn(true).anyTimes();
        EasyMock.expect(c.hasChain()).andReturn(true).anyTimes();
        EasyMock.expect(c.getChain()).andReturn("NEXT_WORKFLOW").anyTimes();
        EasyMock.expect(c.getTokenFirst()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getTokenBuffer()).andReturn(1024).anyTimes();
        EasyMock.expect(c.getStream()).andReturn(false).anyTimes();
        EasyMock.expect(c.getMessage()).andReturn(Message.build(ObjectBuilder.buildLLMQuery())).anyTimes();
        EasyMock.expect(c.getContainHistories()).andReturn(true).anyTimes();
        EasyMock.expect(c.getHistories()).andReturn(null).anyTimes();
        EasyMock.expect(c.getPrefix()).andReturn("").anyTimes();
        EasyMock.expect(c.getSuffix()).andReturn("").anyTimes();
        EasyMock.expect(c.getNotifier(Notifier.LOCALHOST)).andReturn(Notifier.LOCALHOST).anyTimes();
        EasyMock.expect(c.hasNotifier()).andReturn(false).anyTimes();
        EasyMock.replay(s, c);
        TrackFunCallService t = EasyMock.createMock(TrackFunCallService.class);
        EasyMock.replay(t);
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(t)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(r)
                .providerReason(ObjectBuilder.getProviderReason())
                .signalStream(s)
                .historyStore(h)
                .namesService(ObjectBuilder.buildNamesService())
                .request(c)
                .build()) {
            @Override
            protected void storeConversation(String content) throws Exception {
            }

            @Override
            protected void notifySegment() throws Exception {

            }
        };
        File rootDir = new File(ResourceUtils.getURL("classpath:Anthropic_response_funcall_stream").getFile());
        File[] dirs = rootDir.listFiles();
        Arrays.sort(dirs, NameFileComparator.NAME_COMPARATOR); // 名字升序排列
        for (File dir : dirs) {
            stream.stream(FileUtils.readFileToString(dir, "UTF-8"));
        }
        Assert.assertEquals("我来帮您查询第10周的食材和烹饪方法。\nOK", stream.getContentBuffer().toString());
        Assert.assertEquals(Integer.valueOf(1), Integer.valueOf(stream.getProviderFunRequests().size()));
        Assert.assertEquals("call_function_o218h2t0pp0r_1", stream.getProviderFunRequests().getFirst().getId());
        Assert.assertEquals("Workflow_funcall_workflow__materials", stream.getProviderFunRequests().getFirst().getName());
        Assert.assertEquals("{\"week\":10}", JsonUtils.write(stream.getProviderFunRequests().getFirst().getArgs()));
        Assert.assertEquals("{\"type\":\"tool_use\",\"id\":\"call_function_o218h2t0pp0r_1\",\"name\":\"Workflow_funcall_workflow__materials\",\"input\":{\"week\":10}}", JsonUtils.write(stream.getProviderFunRequests().getFirst().getRefer()));
    }

    /**
     * 覆盖 {@link AnthropicStream#cacheStatistic(Map)}：流式 message_start 的 usage 位于 message.usage，
     * 应能正确提取 cache 和 total。
     */
    @Test
    public void testCacheStatistic_readsMessageStartUsage() throws Exception {
        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(new MessageDelegate(ObjectBuilder.buildLLMQuery()));
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(null)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(null)
                .providerReason(null)
                .signalStream(null)
                .historyStore(null)
                .namesService(ObjectBuilder.buildNamesService())
                .request(request)
                .build());
        Map<String, Object> usage = new HashMap<>();
        usage.put("input_tokens", 60);
        usage.put("output_tokens", 0);
        usage.put("cache_creation_input_tokens", 10);
        usage.put("cache_read_input_tokens", 25);
        Map<String, Object> message = new HashMap<>();
        message.put("usage", usage);
        Map<String, Object> body = new HashMap<>();
        body.put("type", "message_start");
        body.put("message", message);
        stream.cacheStatistic(body);
        Assert.assertNotNull(stream.tokenData);
        Assert.assertEquals(Integer.valueOf(95), stream.tokenData.getInput());
        Assert.assertEquals(Integer.valueOf(35), stream.tokenData.getCache());
        Assert.assertEquals(Integer.valueOf(95), stream.tokenData.getTotal());
    }

    /**
     * 覆盖 {@link AnthropicStream#tokenStatistic(Map)}：先经 cacheStatistic 生成 tokenData，
     * 再写入 segment.usage（cache、total）。
     */
    @Test
    public void testTokenStatistic_withUsage_callsStatAndSetsSegmentUsage() throws Exception {
        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(new MessageDelegate(ObjectBuilder.buildLLMQuery()));
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(null)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(null)
                .providerReason(null)
                .signalStream(null)
                .historyStore(null)
                .namesService(ObjectBuilder.buildNamesService())
                .request(request)
                .build());
        Map<String, Object> usage = new HashMap<>();
        usage.put("input_tokens", 60);
        usage.put("output_tokens", 0);
        usage.put("cache_read_input_tokens", 25);
        Map<String, Object> body = new HashMap<>();
        body.put("usage", usage);
        stream.cacheStatistic(body);
        stream.tokenStatistic(body);
        Assert.assertNotNull(stream.getSegment().getUsage());
        Assert.assertEquals(Integer.valueOf(25), stream.getSegment().getUsage().getCache());
        Assert.assertEquals(Integer.valueOf(85), stream.getSegment().getUsage().getTotal());
    }

    /**
     * 覆盖 {@link AnthropicStream#tokenStatistic(Map)}：cache==0 且 total==0 时不设置 segment.usage。
     */
    @Test
    public void testTokenStatistic_zeroCacheAndTotal_doesNotStat() throws Exception {
        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(new MessageDelegate(ObjectBuilder.buildLLMQuery()));
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(null)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(null)
                .providerReason(null)
                .signalStream(null)
                .historyStore(null)
                .namesService(ObjectBuilder.buildNamesService())
                .request(request)
                .build());
        Map<String, Object> usage = new HashMap<>();
        usage.put("input_tokens", 0);
        usage.put("output_tokens", 0);
        usage.put("cache_read_input_tokens", 0);
        Map<String, Object> body = new HashMap<>();
        body.put("usage", usage);
        stream.cacheStatistic(body);
        stream.tokenStatistic(body);
        Assert.assertNull(stream.getSegment().getUsage());
    }

    /**
     * 覆盖 {@link AnthropicStream#stream(String)}：去掉空行后若 source 为空则早退返回 false。
     */
    @Test
    public void testStream_emptyAfterBlankLineFilter_returnsFalse() throws Exception {
        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(new MessageDelegate(ObjectBuilder.buildLLMQuery()));
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .trackFunCallService(null)
                .tokenStatistic(ObjectBuilder.buildTokenStatistic())
                .mediaInlineService(ObjectBuilder.buildMediaInlineService())
                .notifierService(ObjectBuilder.buildNotifierManagerWithimplement())
                .providerReason(null)
                .signalStream(null)
                .historyStore(ObjectBuilder.buildMockHistoryWithStore())
                .namesService(ObjectBuilder.buildNamesService())
                .request(request)
                .build());

        Assert.assertFalse("empty string", stream.stream(""));
        Assert.assertFalse("only spaces", stream.stream("   "));
        Assert.assertFalse("only newlines", stream.stream("\n\n"));
        Assert.assertFalse("blank lines only", stream.stream("  \n  \n  "));
    }

    @Test
    public void takeoverDuringStreamAndAtOnceStillRecordsUsage() throws Exception {
        AnthropicRequest request = new AnthropicRequest();
        request.setMessage(new MessageDelegate(ObjectBuilder.buildLLMQuery()));
        AtomicInteger statisticCount = new AtomicInteger();
        AnthropicStream stream = new AnthropicStream(ProviderStreamConfig.<AnthropicRequest>builder()
                .request(request)
                .build()) {
            @Override
            protected void addReason(Map<String, Object> message, Boolean finished) {
            }

            @Override
            protected String addContent(String text, Boolean finished) {
                return text;
            }

            @Override
            protected void responseCheck() {
            }

            @Override
            protected void notifyProcess() {
                throw TakeoverException.create();
            }

            @Override
            protected void tokenStatistic(Map<String, Object> body) {
                statisticCount.incrementAndGet();
            }
        };

        try {
            stream.stream("event: message_stop\ndata: {\"type\":\"message_stop\"}");
            Assert.fail("stream takeover should propagate");
        } catch (TakeoverException expected) {
            Assert.assertEquals(1, statisticCount.get());
        }

        try {
            stream.atonce("{\"id\":\"id\",\"content\":[{\"type\":\"text\",\"text\":\"answer\"}]}");
            Assert.fail("at-once takeover should propagate");
        } catch (TakeoverException expected) {
            Assert.assertEquals(2, statisticCount.get());
        }
    }
}
