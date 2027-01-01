package ai.open.right.workflow.mcp.client.impl;

import ai.open.right.ObjectBuilder;
import ai.open.right.workflow.flow.llm.store.history.History;
import ai.open.right.workflow.mcp.client.McpClient;
import ai.open.right.workflow.mcp.client.McpResult;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import ai.open.right.workflow.mcp.client.impl.McpClientServiceImpl.McpConfig;
import org.apache.commons.pool2.BasePooledObjectFactory;
import org.apache.commons.pool2.PooledObject;
import org.apache.commons.pool2.impl.DefaultPooledObject;
import org.apache.commons.pool2.impl.GenericObjectPool;
import org.apache.commons.pool2.impl.GenericObjectPoolConfig;
import org.junit.Assert;
import org.junit.Test;

import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.AbstractExecutorService;
import java.util.concurrent.TimeUnit;

public class McpClientResponseMetadataTest {

    @Test
    public void operationsExposeCodeAndMemoryWhileListOperationsOnlyReturnItems() throws Exception {
        Map<String, Object> directMeta = meta(916, "recommended memory");
        Map<String, Object> toolsCall = new HashMap<>(directMeta);
        toolsCall.put("content", Collections.singletonList(Collections.singletonMap("type", "text")));
        Map<String, Object> promptGet = new HashMap<>(directMeta);
        promptGet.put("messages", Collections.singletonList(Map.of(
                "role", "user", "content", Map.of("type", "text", "text", "prompt text"))));
        Map<String, Object> resourcesRead = new HashMap<>(directMeta);
        resourcesRead.put("contents", Collections.singletonList(Map.of("mimeType", "text/plain", "text", "resource text")));
        Map<String, Object> toolList = new HashMap<>(directMeta);
        toolList.put("tools", Collections.singletonList(Map.of("name", "tool", "description", "tool description")));
        Map<String, Object> promptList = new HashMap<>(directMeta);
        promptList.put("prompts", Collections.singletonList(Map.of("name", "prompt", "description", "prompt description", "arguments", Collections.emptyList())));
        Map<String, Object> resourceList = new HashMap<>(directMeta);
        resourceList.put("resources", Collections.singletonList(Map.of("name", "resource", "uri", "resource://item")));
        Map<String, Object> resourceTemplateList = new HashMap<>(directMeta);
        resourceTemplateList.put("resourceTemplates", Collections.singletonList(Map.of("name", "template", "uriTemplate", "resource://{id}")));

        McpClient client = new McpClient() {
            @Override
            public Map<String, Object> toolsCall(String name, Map<String, Object> arguments, McpDimension dimension) {
                return toolsCall;
            }

            @Override
            public Map<String, Object> promptGet(String name, Map<String, Object> arguments, McpDimension dimension) {
                return promptGet;
            }

            @Override
            public Map<String, Object> resourcesRead(String uri, McpDimension dimension) {
                return resourcesRead;
            }

            @Override
            public Map<String, Object> toolsList(McpDimension dimension) {
                return toolList;
            }

            @Override
            public Map<String, Object> promptList(McpDimension dimension) {
                return promptList;
            }

            @Override
            public Map<String, Object> resourcesList(McpDimension dimension) {
                return resourceList;
            }

            @Override
            public Map<String, Object> resourcesTemplatesList(McpDimension dimension) {
                return resourceTemplateList;
            }
        };

        try (ServiceFixture fixture = new ServiceFixture(client)) {
            McpClientServiceImpl service = fixture.service;
            McpDimension dimension = McpDimension.builder().build();

            McpResult<List<Map<String, Object>>> toolResult = service.toolsCall("client", "tool", Collections.emptyMap(), dimension);
            assertMetadata(toolResult);
            Assert.assertEquals(1, toolResult.getResult().size());

            McpResult<List<History>> promptResult = service.promptGet("client", "prompt", Collections.emptyMap(), null, dimension);
            assertMetadata(promptResult);
            Assert.assertEquals("prompt text", promptResult.getResult().get(0).getContent());

            McpResult<String> resourceResult = service.resourcesRead("client", "resource://item", null, dimension);
            assertMetadata(resourceResult);
            Assert.assertEquals("resource text" + System.lineSeparator(), resourceResult.getResult());

            Assert.assertEquals(1, service.toolsList("client", dimension).size());
            Assert.assertEquals(1, service.promptList("client", dimension).size());
            Assert.assertEquals(1, service.resourcesList("client", dimension).size());
            Assert.assertEquals(1, service.resourcesTemplatesList("client", dimension).size());
        }
    }

    private static void assertMetadata(McpResult<?> result) {
        Assert.assertEquals(Integer.valueOf(916), result.getCode());
        Assert.assertEquals("recommended memory", result.getMemory());
        Assert.assertTrue(result.isCode(916));
        Assert.assertTrue(result.hasMemory());
    }

    private static Map<String, Object> meta(Integer code, String memory) {
        Map<String, Object> meta = new HashMap<>();
        meta.put("right/code", code);
        meta.put("right/memory", memory);
        return Collections.singletonMap("_meta", meta);
    }

    private static class ServiceFixture implements AutoCloseable {
        private final McpClientServiceImpl service = new McpClientServiceImpl();
        private final GenericObjectPool<McpClient> pool;

        private ServiceFixture(McpClient client) throws Exception {
            GenericObjectPoolConfig<McpClient> poolConfig = new GenericObjectPoolConfig<>();
            poolConfig.setMaxTotal(1);
            poolConfig.setMaxIdle(1);
            this.pool = new GenericObjectPool<>(new BasePooledObjectFactory<McpClient>() {
                @Override
                public McpClient create() throws Exception {
                    return client;
                }

                @Override
                public PooledObject<McpClient> wrap(McpClient object) {
                    return new DefaultPooledObject<>(object);
                }
            }, poolConfig);
            this.service.setExecutorService(new DirectExecutorService());
            this.service.setBorrow(1000);
            this.service.setNamesService(ObjectBuilder.buildNamesService());
            this.service.getClients().put("client", McpConfig.builder().client(this.pool).timeout(1000).build());
        }

        @Override
        public void close() {
            this.pool.close();
        }
    }

    private static class DirectExecutorService extends AbstractExecutorService {
        private volatile boolean shutdown;

        @Override
        public void shutdown() {
            this.shutdown = true;
        }

        @Override
        public java.util.List<Runnable> shutdownNow() {
            this.shutdown = true;
            return Collections.emptyList();
        }

        @Override
        public boolean isShutdown() {
            return this.shutdown;
        }

        @Override
        public boolean isTerminated() {
            return this.shutdown;
        }

        @Override
        public boolean awaitTermination(long timeout, TimeUnit unit) {
            return this.shutdown;
        }

        @Override
        public void execute(Runnable command) {
            command.run();
        }
    }
}
