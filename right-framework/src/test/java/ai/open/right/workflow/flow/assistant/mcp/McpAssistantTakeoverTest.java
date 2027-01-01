package ai.open.right.workflow.flow.assistant.mcp;

import ai.open.right.ObjectBuilder;
import ai.open.right.TakeoverException;
import ai.open.right.protocol.Protocol;
import ai.open.right.protocol.ProtocolCode;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.config.McpConfig;
import ai.open.right.workflow.flow.config.WorkflowConfig;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.store.history.History;
import ai.open.right.workflow.mcp.client.McpClientService;
import ai.open.right.workflow.mcp.client.McpResult;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.rewrtier.impl.McpRewriteServiceImpl;
import ai.open.right.workflow.mcp.client.trigger.impl.McpTriggerServiceImpl;
import ai.open.right.workflow.notify.Notifier;
import ai.open.right.netty.chat.distribute.NettyRequest;
import org.easymock.EasyMock;
import org.junit.Assert;
import org.junit.Test;
import org.springframework.beans.BeanUtils;

import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

public class McpAssistantTakeoverTest {

    private static final String MEMORY = "remember this";

    @Test
    public void promptGetWritesDirectResponseAndThrowsTakeover() throws Exception {
        RecordingTask task = new RecordingTask();
        task.setQuery("{}");
        McpDimension dimension = dimension();
        History history = new History();
        McpResult<List<History>> result = response(Collections.singletonList(history));
        McpClientService client = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(client.promptGet(EasyMock.eq("client"), EasyMock.eq("prompt"), EasyMock.anyObject(Map.class),
                EasyMock.anyObject(ai.open.right.workflow.mcp.client.McpRuntime.class), EasyMock.same(dimension)))
                .andReturn(result).once();
        EasyMock.replay(client);

        McpPromptGetAssistant assistant = new McpPromptGetAssistant() {
            @Override
            protected McpDimension buildMcpDimension(String workflow, McpConfig config, WorkflowTask workTask) {
                return dimension;
            }

            @Override
            public void chainOr2Endpoint(WorkflowConfig config, WorkflowTask workTask, String content) {
                Assert.fail("direct response must stop before chaining to the model");
            }
        };
        configure(assistant, client);
        assistant.setMcpRewriteService(new McpRewriteServiceImpl());
        assistant.setMcpTriggerService(new McpTriggerServiceImpl());

        assertTakeover(() -> assistant.execute(workflowConfig(), task), MEMORY);

        assertDirectSegment(task, "workflow", "biz");
        Assert.assertEquals(JsonUtils.write(Collections.singletonList(history)), task.written.getContent());
        EasyMock.verify(client);
    }

    @Test
    public void toolsCallWritesDirectResponseAndThrowsTakeover() throws Exception {
        RecordingTask task = new RecordingTask();
        task.setQuery("{}");
        McpDimension dimension = dimension();
        Map<String, Object> text = new HashMap<>();
        text.put("type", "text");
        text.put("text", "<form>direct</form>");
        McpResult<List<Map<String, Object>>> result = response(Collections.singletonList(text));
        McpClientService client = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(client.toolsCall(EasyMock.eq("client"), EasyMock.eq("prompt"), EasyMock.anyObject(Map.class), EasyMock.same(dimension)))
                .andReturn(result).once();
        EasyMock.replay(client);

        McpToolsCallAssistant assistant = new McpToolsCallAssistant() {
            @Override
            protected McpDimension buildMcpDimension(String workflow, McpConfig config, WorkflowTask workTask) {
                return dimension;
            }

            @Override
            public void chainOr2Endpoint(WorkflowConfig config, WorkflowTask workTask, String content) {
                Assert.fail("direct response must stop before chaining to the model");
            }
        };
        configure(assistant, client);
        assistant.setMcpRewriteService(new McpRewriteServiceImpl());
        assistant.setMcpTriggerService(new McpTriggerServiceImpl());

        assertTakeover(() -> assistant.execute(workflowConfig(), task), MEMORY);

        assertDirectSegment(task, "workflow", "biz");
        Assert.assertEquals("<form>direct</form>", task.written.getContent());
        EasyMock.verify(client);
    }

    @Test
    public void resourceReadWritesDirectResponseAndThrowsTakeover() throws Exception {
        RecordingTask task = new RecordingTask();
        task.setQuery("{\"uri\":\"resource://item\"}");
        McpDimension dimension = McpDimension.builder().client("client").name("resource://item").workflow("workflow").biz("biz").build();
        McpResult<String> result = response("direct resource");
        McpClientService client = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(client.resourcesRead(EasyMock.eq("client"), EasyMock.eq("resource://item"),
                EasyMock.anyObject(ai.open.right.workflow.mcp.client.McpRuntime.class), EasyMock.same(dimension)))
                .andReturn(result).once();
        EasyMock.replay(client);

        McpResourceReadAssistant assistant = new McpResourceReadAssistant() {
            @Override
            protected McpDimension buildMcpDimension(String workflow, McpConfig config, WorkflowTask workTask) {
                return dimension;
            }

            @Override
            public void chainOr2Endpoint(WorkflowConfig config, WorkflowTask workTask, String content) {
                Assert.fail("direct response must stop before chaining to the model");
            }
        };
        configure(assistant, client);
        assistant.setMcpRewriteService(new McpRewriteServiceImpl());
        assistant.setMcpTriggerService(new McpTriggerServiceImpl());

        assertTakeover(() -> assistant.execute(workflowConfig(), task), MEMORY);

        assertDirectSegment(task, "workflow", "biz");
        Assert.assertEquals("direct resource", task.written.getContent());
        EasyMock.verify(client);
    }

    @Test
    public void redirectResponseWithDifferentCodeDoesNotWriteOrThrow() throws Exception {
        RecordingTask task = new RecordingTask();
        McpAssistant assistant = new McpAssistant();
        assistant.setRedirectCode(916);
        McpResult<String> result = new McpResult<>(meta(915, MEMORY));
        result.setResult("ordinary result");

        assistant.redirectResponse(dimension(), new McpConfig(), result, task);

        Assert.assertNull(task.written);
    }

    @Test
    public void redirectResponseWithNullResultDoesNotWriteOrThrow() throws Exception {
        RecordingTask task = new RecordingTask();
        McpAssistant assistant = new McpAssistant();
        assistant.setRedirectCode(916);

        assistant.redirectResponse(dimension(), new McpConfig(), null, task);

        Assert.assertNull(task.written);
    }

    @Test
    public void redirectResponseWithoutMemoryThrowsTakeoverWithEmptyMessage() throws Exception {
        RecordingTask task = new RecordingTask();
        McpAssistant assistant = new McpAssistant();
        assistant.setRedirectCode(916);
        McpResult<String> result = new McpResult<>(meta(916, null));
        result.setResult("direct response");

        assertTakeover(() -> assistant.redirectResponse(dimension(), new McpConfig(), result, task), "");

        Assert.assertEquals("direct response", task.written.getContent());
    }

    @Test
    public void toolsCallDirectResponseUnwrapsSingleTextContent() throws Exception {
        McpToolsCallAssistant assistant = new McpToolsCallAssistant();
        Map<String, Object> text = new HashMap<>();
        text.put("type", "text");
        text.put("text", "<form>direct</form>");
        McpResult<List<Map<String, Object>>> result = response(Collections.singletonList(text));

        Assert.assertEquals("<form>direct</form>", assistant.buildResultContent(dimension(), new McpConfig(), result, new RecordingTask()));
    }

    @Test
    public void toolsCallDirectResponseSerializesMultipleContentItems() throws Exception {
        McpToolsCallAssistant assistant = new McpToolsCallAssistant();
        List<Map<String, Object>> content = Arrays.asList(
                Collections.singletonMap("type", "text"),
                Collections.singletonMap("type", "image"));
        McpResult<List<Map<String, Object>>> result = response(content);

        Assert.assertEquals(JsonUtils.write(content), assistant.buildResultContent(dimension(), new McpConfig(), result, new RecordingTask()));
    }

    @Test
    public void toolsCallRejectsEmptyResultBeforeDirectResponse() throws Exception {
        RecordingTask task = new RecordingTask();
        task.setQuery("{}");
        McpDimension dimension = dimension();
        McpClientService client = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(client.toolsCall(EasyMock.eq("client"), EasyMock.eq("prompt"), EasyMock.anyObject(Map.class), EasyMock.same(dimension)))
                .andReturn(response(Collections.emptyList())).once();
        EasyMock.replay(client);

        McpToolsCallAssistant assistant = new McpToolsCallAssistant() {
            @Override
            protected McpDimension buildMcpDimension(String workflow, McpConfig config, WorkflowTask workTask) {
                return dimension;
            }

            @Override
            public void chainOr2Endpoint(WorkflowConfig config, WorkflowTask workTask, String content) {
                Assert.fail("empty MCP results must stop before chaining");
            }
        };
        configure(assistant, client);
        assistant.setMcpRewriteService(new McpRewriteServiceImpl());
        assistant.setMcpTriggerService(new McpTriggerServiceImpl());

        assertIllegalArgument(() -> assistant.execute(workflowConfig(), task));
        Assert.assertNull(task.written);
        EasyMock.verify(client);
    }

    @Test
    public void promptGetRejectsEmptyResultBeforeDirectResponse() throws Exception {
        RecordingTask task = new RecordingTask();
        task.setQuery("{}");
        McpDimension dimension = dimension();
        McpClientService client = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(client.promptGet(EasyMock.eq("client"), EasyMock.eq("prompt"), EasyMock.anyObject(Map.class),
                EasyMock.anyObject(ai.open.right.workflow.mcp.client.McpRuntime.class), EasyMock.same(dimension)))
                .andReturn(response(Collections.emptyList())).once();
        EasyMock.replay(client);

        McpPromptGetAssistant assistant = new McpPromptGetAssistant() {
            @Override
            protected McpDimension buildMcpDimension(String workflow, McpConfig config, WorkflowTask workTask) {
                return dimension;
            }

            @Override
            public void chainOr2Endpoint(WorkflowConfig config, WorkflowTask workTask, String content) {
                Assert.fail("empty MCP results must stop before chaining");
            }
        };
        configure(assistant, client);
        assistant.setMcpRewriteService(new McpRewriteServiceImpl());
        assistant.setMcpTriggerService(new McpTriggerServiceImpl());

        assertIllegalArgument(() -> assistant.execute(workflowConfig(), task));
        Assert.assertNull(task.written);
        EasyMock.verify(client);
    }

    @Test
    public void resourceReadRejectsBlankResultBeforeDirectResponse() throws Exception {
        RecordingTask task = new RecordingTask();
        task.setQuery("{\"uri\":\"resource://item\"}");
        McpDimension dimension = McpDimension.builder().client("client").name("resource://item").workflow("workflow").biz("biz").build();
        McpClientService client = EasyMock.createMock(McpClientService.class);
        EasyMock.expect(client.resourcesRead(EasyMock.eq("client"), EasyMock.eq("resource://item"),
                EasyMock.anyObject(ai.open.right.workflow.mcp.client.McpRuntime.class), EasyMock.same(dimension)))
                .andReturn(response(" ")).once();
        EasyMock.replay(client);

        McpResourceReadAssistant assistant = new McpResourceReadAssistant() {
            @Override
            protected McpDimension buildMcpDimension(String workflow, McpConfig config, WorkflowTask workTask) {
                return dimension;
            }

            @Override
            public void chainOr2Endpoint(WorkflowConfig config, WorkflowTask workTask, String content) {
                Assert.fail("blank MCP results must stop before chaining");
            }
        };
        configure(assistant, client);
        assistant.setMcpRewriteService(new McpRewriteServiceImpl());
        assistant.setMcpTriggerService(new McpTriggerServiceImpl());

        assertIllegalArgument(() -> assistant.execute(workflowConfig(), task));
        Assert.assertNull(task.written);
        EasyMock.verify(client);
    }

    private static void configure(McpAssistant assistant, McpClientService client) {
        assistant.setRedirectCode(916);
        assistant.setMcpClientService(client);
    }

    private static WorkflowConfig workflowConfig() {
        McpConfig mcpConfig = new McpConfig();
        mcpConfig.setClient("client");
        mcpConfig.setName("prompt");
        WorkflowConfig config = new WorkflowConfig();
        config.setMcpConfig(mcpConfig);
        return config;
    }

    private static McpDimension dimension() {
        return McpDimension.builder().client("client").name("prompt").workflow("workflow").biz("biz").build();
    }

    private static Map<String, Object> meta(Integer code, String memory) {
        Map<String, Object> meta = new HashMap<>();
        meta.put("right/code", code);
        if (memory != null) {
            meta.put("right/memory", memory);
        }
        return Collections.singletonMap("_meta", meta);
    }

    private static <T> McpResult<T> response(T value) {
        McpResult<T> result = new McpResult<>(meta(916, MEMORY));
        result.setResult(value);
        return result;
    }

    private static void assertTakeover(ThrowingRunnable action, String message) throws Exception {
        try {
            action.run();
            Assert.fail("expected TakeoverException");
        } catch (TakeoverException exception) {
            Assert.assertEquals(message, exception.getMessage());
            Assert.assertEquals(ProtocolCode.I001, exception.getCode());
            Assert.assertTrue(exception.getSilent());
        }
    }

    private static void assertIllegalArgument(ThrowingRunnable action) throws Exception {
        try {
            action.run();
            Assert.fail("expected IllegalArgumentException");
        } catch (IllegalArgumentException expected) {
            // Empty MCP response must be rejected before direct return.
        }
    }

    private static void assertDirectSegment(RecordingTask task, String workflow, String biz) {
        Assert.assertNotNull(task.written);
        Assert.assertEquals(ProtocolCode.C0, task.written.getCode());
        Assert.assertEquals(Notifier.SOURCE, task.written.getNotifier());
        Assert.assertEquals(Protocol.CHAT, task.written.getProtocol());
        Assert.assertEquals(workflow, task.written.getWorkflow());
        Assert.assertEquals(biz, task.written.getBiz());
        Assert.assertEquals(task.getMetadata(), task.written.getMetadata());
    }

    private interface ThrowingRunnable {
        void run() throws Exception;
    }

    private static class RecordingTask extends NettyRequest {
        private Segment written;

        private RecordingTask() {
            BeanUtils.copyProperties(ObjectBuilder.buildWorkflowTask(), this);
        }

        @Override
        public void writeSource(Segment segment) {
            this.written = segment;
        }
    }
}
