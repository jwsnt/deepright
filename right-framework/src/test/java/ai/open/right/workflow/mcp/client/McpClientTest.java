package ai.open.right.workflow.mcp.client;

import ai.open.right.ObjectBuilder;
import ai.open.right.WorkflowException;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.stdio.McpStdioClient;
import ai.open.right.workflow.mcp.client.stdio.McpStdioClientTest;
import com.fasterxml.jackson.core.JsonParseException;
import org.junit.Assert;
import org.junit.Test;
import org.springframework.util.StringUtils;

import java.io.File;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;

public class McpClientTest {

    @Test
    public void testClientTimeoutConstructors() {
        McpClient defaultTimeoutClient = new McpClient() {
        };
        McpClient configuredTimeoutClient = new McpClient(1234) {
        };

        Assert.assertEquals(Integer.valueOf(Integer.MAX_VALUE), defaultTimeoutClient.getTimeout());
        Assert.assertEquals(Integer.valueOf(1234), configuredTimeoutClient.getTimeout());
    }

    @Test(expected = WorkflowException.class)
    public void testErrorStream() throws Exception {
        McpClient client = new TransportMcpClient(false);
        client.setStdInput(new McpIOReader() {
            private boolean read;

            @Override
            public String readLine() {
                if (!read) {
                    read = true;
                    return "HELLO";
                }
                return null;
            }

            @Override
            public void close() {
            }
        });
        try {
            client.response(new McpRequest(McpProtocol.PROTOCOL_TOOLS_CALL), false);
        } catch (WorkflowException e) {
            Assert.assertEquals("Mcp server response cannot be parsed, PROTOCOL_TOOLS_CALL: HELLO", e.getMessage());
            throw e;
        }
    }

    @Test(expected = Exception.class)
    public void testParser() throws Exception {
        if (!StringUtils.hasText(McpStdioClientTest.PYTHON)) {
            return;
        }
        String command = McpStdioClientTest.PYTHON + File.separator + "python3";
        new McpStdioClient("SQLite Explorer", Integer.MAX_VALUE, command, "src/test/resources/mcp/sqllite_server.py") {

            private int json = 0;

            @Override
            protected McpResponse response(McpRequest request, Boolean interrupt) throws Exception {
                Exception e = json == 0 ? new JsonParseException("OK") : new WorkflowException();
                json++;
                throw e;
            }
        };
    }

    @Test
    public void testPromptGetEmptyArgs() throws Exception {
        McpClient client = new McpClient() {
            @Override
            protected McpResponse request(McpDimension dimension, McpRequest request) {
                Assert.assertNotNull(((java.util.Map) request.getParams()).get("arguments"));
                return new McpResponse();
            }
        };
        client.promptGet("NAME", null, null);
    }

    @Test
    public void testResponseThrowsWhenInterruptedBeforeRead() throws Exception {
        McpIOReader reader = new McpIOReader() {
            @Override
            public String readLine() {
                Assert.fail("readLine must not run when thread is already interrupted");
                return null;
            }

            @Override
            public void close() {
            }
        };
        McpClient client = new McpClient() {
        };
        client.setStdInput(reader);
        Thread.currentThread().interrupt();
        try {
            client.response(new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST), false);
            Assert.fail("expected InterruptedException");
        } catch (InterruptedException e) {
            Assert.assertEquals("MCP response reading interrupted", e.getMessage());
        } finally {
            Thread.interrupted();
        }
    }

    @Test
    public void testResponseThrowsWhenInterruptedAfterNonJsonLine() throws Exception {
        AtomicInteger readCount = new AtomicInteger();
        McpIOReader reader = new McpIOReader() {
            @Override
            public String readLine() {
                Assert.assertEquals(1, readCount.incrementAndGet());
                // 读完一行非 JSON 后下一轮循环开头会检查中断；在此处打断当前线程
                Thread.currentThread().interrupt();
                return "stderr-noise";
            }

            @Override
            public void close() {
            }
        };
        McpClient client = new McpClient() {
        };
        client.setStdInput(reader);
        try {
            client.response(new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST), false);
            Assert.fail("expected InterruptedException");
        } catch (InterruptedException e) {
            Assert.assertEquals("MCP response reading interrupted", e.getMessage());
            Assert.assertEquals(1, readCount.get());
        } finally {
            Thread.interrupted();
        }
    }

    @Test
    public void testStdOutputStdInputGetterSetter() {
        McpIOWriter writer = new McpIOWriter() {
            @Override
            public void flush(McpDimension dimension, McpRequest request) {
            }

            @Override
            public void write(String content) {
            }

            @Override
            public void close() {
            }
        };
        McpIOReader reader = new McpIOReader() {
            @Override
            public String readLine() {
                return null;
            }

            @Override
            public void close() {
            }
        };
        McpClient client = new McpClient() {
        };
        client.setStdOutput(writer);
        client.setStdInput(reader);
        Assert.assertSame(writer, client.getStdOutput());
        Assert.assertSame(reader, client.getStdInput());
    }

    @Test
    public void testRequestSerializesModernMetadataAndPassesRequestToWriter() throws Exception {
        assertNotificationSerialization(true);
    }

    @Test
    public void testRequestKeepsLegacyNotificationWithoutMetadata() throws Exception {
        assertNotificationSerialization(false);
    }

    @Test
    public void testRequestReadsResponseForRequestProtocol() throws Exception {
        TransportMcpClient client = new TransportMcpClient(false);
        RecordingWriter writer = new RecordingWriter();
        client.setStdOutput(writer);
        client.setStdInput(new FixedReader("{\"jsonrpc\":\"2.0\",\"id\":\"request-1\",\"result\":{\"tools\":[]}}"));
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST);
        request.id = "request-1";

        McpResponse response = client.request(null, request, false);

        Assert.assertEquals(request.id, response.getId());
        Assert.assertSame(request, writer.flushedRequest);
    }

    private void assertNotificationSerialization(boolean modern) throws Exception {
        TransportMcpClient client = new TransportMcpClient(modern);
        RecordingWriter writer = new RecordingWriter();
        client.setStdOutput(writer);
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_INITIALIZED);

        Assert.assertNull(client.request(null, request));

        Assert.assertEquals(2, writer.content.size());
        Assert.assertEquals(System.lineSeparator(), writer.content.get(1));
        Assert.assertSame(request, writer.flushedRequest);
        Map<String, Object> json = JsonUtils.read(writer.content.get(0), Map.class);
        Assert.assertEquals("notifications/initialized", json.get("method"));
        if (modern) {
            Map<String, Object> params = Map.class.cast(json.get("params"));
            Assert.assertEquals(McpModern.VERSION,
                    Map.class.cast(params.get("_meta")).get("io.modelcontextprotocol/protocolVersion"));
        } else {
            Assert.assertFalse(json.containsKey("params"));
        }
    }

    @Test
    public void testResponseSkipsNonJsonAndUnmatchedIdUntilMatchingResponse() throws Exception {
        TransportMcpClient client = new TransportMcpClient(false);
        client.setTimeout(5000);
        client.setStdInput(new SequenceReader(Arrays.asList(
                "SSE ping",
                "{\"jsonrpc\":\"2.0\",\"id\":\"other\",\"result\":{}}",
                "{\"jsonrpc\":\"2.0\",\"id\":\"same\",\"result\":{\"ok\":true}}")));
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST);
        request.id = "same";

        Assert.assertEquals(Boolean.TRUE, Map.class.cast(client.response(request, false).getResult()).get("ok"));
    }

    @Test
    public void testResponseTimesOutWhileReadingNonJson() throws Exception {
        TransportMcpClient client = new TransportMcpClient(false);
        client.setTimeout(0);
        client.setStdInput(new FixedReader("incomplete-json"));
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST);
        request.id = "same";

        try {
            client.response(request, false);
            Assert.fail("expected a response timeout");
        } catch (WorkflowException e) {
            Assert.assertEquals("MCP response is timeout: 0", e.getMessage());
        }
    }

    @Test
    public void testResponseTimesOutWhileOnlyUnmatchedIdsArrive() throws Exception {
        TransportMcpClient client = new TransportMcpClient(false);
        client.setTimeout(0);
        client.setStdInput(new FixedReader("{\"jsonrpc\":\"2.0\",\"id\":\"other\",\"result\":{}}"));
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST);
        request.id = "same";

        try {
            client.response(request, false);
            Assert.fail("expected a response timeout");
        } catch (WorkflowException e) {
            Assert.assertEquals("MCP response is timeout: 0", e.getMessage());
        }
    }

    @Test
    public void testResponseFailsFastOnJsonRpcErrorBeforeCheckingId() throws Exception {
        TransportMcpClient client = new TransportMcpClient(false);
        client.setTimeout(5000);
        client.setStdInput(new FixedReader("{\"jsonrpc\":\"2.0\",\"id\":\"other\",\"error\":{\"code\":-32601,\"message\":\"failed\"}}"));
        McpRequest request = new McpRequest(McpProtocol.PROTOCOL_TOOLS_LIST);
        request.id = "same";

        try {
            client.response(request, false);
            Assert.fail("expected the JSON-RPC error to fail fast");
        } catch (WorkflowException e) {
            Assert.assertEquals("MCP response error={failed}, code={-32601}", e.getMessage());
        }
    }

    @Test
    public void testLegacyInitializationAndInitializedNotification() throws Exception {
        Map<String, Object> result = new HashMap<>();
        result.put("protocolVersion", McpClient.VERSION);
        result.put("serverInfo", Collections.singletonMap("name", "server"));
        result.put("instructions", "Use the server tools to count Unicode code points.");
        TestMcpClient client = new TestMcpClient(false, result, null);

        client.init("test");

        Assert.assertEquals("Use the server tools to count Unicode code points.", client.getInstructions());
        Assert.assertEquals(2, client.requests.size());
        Assert.assertEquals(McpProtocol.PROTOCOL_INITIALIZE, client.requests.get(0).getProtocol());
        Assert.assertSame(McpClient.INITIAL, client.requests.get(0).getParams());
        Map<String, Object> initial = client.requests.get(0).getParams();
        Assert.assertEquals(McpClient.VERSION, initial.get("protocolVersion"));
        Assert.assertEquals("right", Map.class.cast(initial.get("clientInfo")).get("name"));
        Assert.assertEquals(Collections.emptyMap(), initial.get("capabilities"));
        Assert.assertEquals(McpProtocol.PROTOCOL_INITIALIZED, client.requests.get(1).getProtocol());
    }

    @Test
    public void testLegacyInitializationAllowsMissingInstructions() throws Exception {
        Map<String, Object> result = new HashMap<>();
        result.put("protocolVersion", McpClient.VERSION);
        TestMcpClient client = new TestMcpClient(false, result, null);

        client.init("test");

        Assert.assertNull(client.getInstructions());
    }

    @Test
    public void testLegacyInitializationRejectsWrongVersion() throws Exception {
        Map<String, Object> result = new HashMap<>();
        result.put("protocolVersion", McpModern.VERSION);
        TestMcpClient client = new TestMcpClient(false, result, null);

        try {
            client.init("test");
            Assert.fail("expected unsupported legacy version to fail");
        } catch (IllegalArgumentException e) {
            Assert.assertEquals("Protocol version is error", e.getMessage());
            Assert.assertEquals(1, client.requests.size());
        }
    }

    @Test
    public void testLegacyInitializationRequiresAResultBody() throws Exception {
        TestMcpClient client = new TestMcpClient(false, null, null);

        try {
            client.init("test");
            Assert.fail("expected a missing result body to fail");
        } catch (IllegalArgumentException e) {
            Assert.assertEquals("Result can not be empty", e.getMessage());
        }
    }

    @Test
    public void testModernDiscoveryAcceptsSupportedVersion() throws Exception {
        Map<String, Object> result = new HashMap<>();
        result.put("supportedVersions", List.of("2025-06-18", McpModern.VERSION));
        result.put("_meta", Collections.singletonMap("io.modelcontextprotocol/serverInfo", Collections.singletonMap("name", "server")));
        result.put("instructions", "Use the server tools to count Unicode code points.");
        TestMcpClient client = new TestMcpClient(true, null, result);

        client.init("test");

        Assert.assertEquals("Use the server tools to count Unicode code points.", client.getInstructions());
        Assert.assertEquals(1, client.requests.size());
        Assert.assertEquals(McpProtocol.PROTOCOL_SERVER_DISCOVER, client.requests.getFirst().getProtocol());
        Assert.assertSame(McpModern.INITIAL, client.requests.getFirst().getParams());
    }

    @Test
    public void testModernDiscoveryAllowsMissingInstructions() throws Exception {
        Map<String, Object> result = new HashMap<>();
        result.put("supportedVersions", List.of(McpModern.VERSION));
        TestMcpClient client = new TestMcpClient(true, null, result);

        client.init("test");

        Assert.assertNull(client.getInstructions());
    }

    @Test
    public void testModernDiscoveryRejectsMissingOrUnsupportedVersions() throws Exception {
        for (List<String> versions : Arrays.asList(Collections.<String>emptyList(), List.of("2025-06-18"))) {
            Map<String, Object> result = new HashMap<>();
            result.put("supportedVersions", versions);
            TestMcpClient client = new TestMcpClient(true, null, result);
            try {
                client.init("test");
                Assert.fail("expected unsupported modern version to fail");
            } catch (IllegalArgumentException e) {
                Assert.assertTrue(e.getMessage().startsWith("Protocol version is error"));
            }
        }
    }

    private static class TestMcpClient extends McpClient {
        private final boolean modern;
        private final Map<String, Object> legacyResult;
        private final Map<String, Object> modernResult;
        private final List<McpRequest> requests = new ArrayList<>();

        private TestMcpClient(boolean modern) {
            this(modern, null, null);
        }

        private TestMcpClient(boolean modern, Map<String, Object> legacyResult, Map<String, Object> modernResult) {
            this.modern = modern;
            this.legacyResult = legacyResult;
            this.modernResult = modernResult;
        }

        @Override
        protected Boolean isModern() {
            return modern;
        }

        @Override
        protected McpResponse request(McpDimension dimension, McpRequest request, Boolean interrupt) {
            requests.add(request);
            McpResponse response = new McpResponse();
            if (request.isProtocol(McpProtocol.PROTOCOL_INITIALIZE)) {
                response.setResult(legacyResult);
            } else if (request.isProtocol(McpProtocol.PROTOCOL_SERVER_DISCOVER)) {
                response.setResult(modernResult);
            }
            return response;
        }
    }

    private static class TransportMcpClient extends McpClient {
        private final boolean modern;

        private TransportMcpClient(boolean modern) {
            this.modern = modern;
        }

        @Override
        protected Boolean isModern() {
            return modern;
        }
    }

    private static class RecordingWriter implements McpIOWriter {
        private final List<String> content = new ArrayList<>();
        private McpRequest flushedRequest;

        @Override
        public void flush(McpDimension dimension, McpRequest request) {
            this.flushedRequest = request;
        }

        @Override
        public void write(String content) {
            this.content.add(content);
        }

        @Override
        public void close() {
        }
    }

    private static class FixedReader implements McpIOReader {
        private final String line;

        private FixedReader(String line) {
            this.line = line;
        }

        @Override
        public String readLine() {
            return line;
        }

        @Override
        public void close() {
        }
    }

    private static class SequenceReader implements McpIOReader {
        private final List<String> lines;
        private int index;

        private SequenceReader(List<String> lines) {
            this.lines = lines;
        }

        @Override
        public String readLine() {
            return index < lines.size() ? lines.get(index++) : null;
        }

        @Override
        public void close() {
        }
    }
}
