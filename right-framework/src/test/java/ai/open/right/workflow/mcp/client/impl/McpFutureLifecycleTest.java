package ai.open.right.workflow.mcp.client.impl;

import ai.open.right.listener.Event;
import ai.open.right.listener.EventListenerService;
import ai.open.right.workflow.mcp.client.McpClient;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import org.apache.commons.pool2.BasePooledObjectFactory;
import org.apache.commons.pool2.PooledObject;
import org.apache.commons.pool2.impl.DefaultPooledObject;
import org.apache.commons.pool2.impl.GenericObjectPool;
import org.apache.commons.pool2.impl.GenericObjectPoolConfig;
import org.junit.Assert;
import org.junit.Test;

import java.util.Collections;
import java.util.Map;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class McpFutureLifecycleTest {

    @Test
    public void closedPooledClientIsInvalidatedAndFollowingCallCreatesReplacement() throws Exception {
        TrackingClientFactory factory = new TrackingClientFactory();
        GenericObjectPool<McpClient> pool = newClientPool(factory);
        McpDimension dimension = McpDimension.builder().build();
        try {
            McpClientServiceImpl.McpFuture firstCall = future(pool, dimension);
            Assert.assertEquals("instructions-1", firstCall.call());
            Assert.assertEquals(1, pool.getNumIdle());

            // Simulate cleanup after a post-call exception, when the client has
            // already been returned to the pool.
            firstCall.close();
            expectClosedClient(future(pool, dimension));

            Assert.assertEquals(1, factory.destroyed.get());
            Assert.assertEquals(0, pool.getNumActive());
            Assert.assertEquals(0, pool.getNumIdle());

            Assert.assertEquals("instructions-2", future(pool, dimension).call());
            Assert.assertEquals(2, factory.created.get());
            Assert.assertEquals(1, pool.getNumIdle());
        } finally {
            pool.close();
        }
    }

    @Test
    public void invocationFailureInvalidatesBorrowedClient() throws Exception {
        TrackingClientFactory factory = new TrackingClientFactory();
        GenericObjectPool<McpClient> pool = newClientPool(factory);
        try {
            try {
                new McpClientServiceImpl.McpFuture(pool, 1000, "missingMethod", null).call();
                Assert.fail("Expected missing method to fail");
            } catch (NoSuchMethodException expected) {
                // The borrowed client must be invalidated on invocation failure.
            }

            Assert.assertEquals(1, factory.created.get());
            Assert.assertEquals(1, factory.destroyed.get());
            Assert.assertEquals(0, pool.getNumActive());
            Assert.assertEquals(0, pool.getNumIdle());
        } finally {
            pool.close();
        }
    }

    @Test
    public void serviceFailureClosesReturnedClientAndLaterCallsReplaceIt() throws Exception {
        TrackingClientFactory factory = new TrackingClientFactory();
        GenericObjectPool<McpClient> pool = newClientPool(factory);
        ExecutorService executor = Executors.newSingleThreadExecutor();
        McpClientServiceImpl service = new McpClientServiceImpl();
        service.setBorrow(1000);
        service.setExecutorService(executor);
        service.getClients().put("client", McpClientServiceImpl.McpConfig.builder()
                .client(pool)
                .timeout(1000)
                .build());
        EventListenerService throwingListener = new EventListenerService() {
            @Override
            public void listen(Event event) throws Exception {
                throw new Exception("listener failed after client returned");
            }
        };
        service.setEventListener(throwingListener);
        McpDimension dimension = McpDimension.builder().build();

        try {
            try {
                service.toolsCall("client", "tool", Collections.emptyMap(), dimension);
                Assert.fail("Expected listener failure");
            } catch (Exception expected) {
                Assert.assertEquals("listener failed after client returned", expected.getMessage());
            }
            Assert.assertEquals(1, pool.getNumIdle());
            Assert.assertEquals(1, factory.created.get());

            service.setEventListener(null);
            try {
                service.toolsCall("client", "tool", Collections.emptyMap(), dimension);
                Assert.fail("Expected the closed pooled client to be rejected");
            } catch (java.util.concurrent.ExecutionException expected) {
                Assert.assertTrue(expected.getCause() instanceof IllegalArgumentException);
                Assert.assertEquals("The mcp client has been closed", expected.getCause().getMessage());
            }
            Assert.assertEquals(1, factory.destroyed.get());
            Assert.assertEquals(0, pool.getNumActive());
            Assert.assertEquals(0, pool.getNumIdle());

            Assert.assertNotNull(service.toolsCall("client", "tool", Collections.emptyMap(), dimension));
            Assert.assertEquals(2, factory.created.get());
        } finally {
            service.destroy();
            executor.shutdownNow();
        }
    }

    private static void expectClosedClient(McpClientServiceImpl.McpFuture future) throws Exception {
        try {
            future.call();
            Assert.fail("Expected a closed pooled client to be rejected");
        } catch (IllegalArgumentException expected) {
            Assert.assertEquals("The mcp client has been closed", expected.getMessage());
        }
    }

    private static McpClientServiceImpl.McpFuture future(GenericObjectPool<McpClient> pool, McpDimension dimension) {
        return new McpClientServiceImpl.McpFuture(pool, 1000, "instructions", new Object[]{dimension});
    }

    private static GenericObjectPool<McpClient> newClientPool(TrackingClientFactory factory) {
        GenericObjectPoolConfig<McpClient> config = new GenericObjectPoolConfig<>();
        config.setMaxTotal(1);
        config.setMaxIdle(1);
        return new GenericObjectPool<>(factory, config);
    }

    private static class TrackingClientFactory extends BasePooledObjectFactory<McpClient> {

        private final AtomicInteger created = new AtomicInteger();
        private final AtomicInteger destroyed = new AtomicInteger();
        @Override
        public McpClient create() {
            int id = this.created.incrementAndGet();
            return new TestMcpClient("instructions-" + id);
        }

        @Override
        public PooledObject<McpClient> wrap(McpClient client) {
            return new DefaultPooledObject<>(client);
        }

        @Override
        public void destroyObject(PooledObject<McpClient> pooled) throws Exception {
            this.destroyed.incrementAndGet();
            pooled.getObject().close();
        }
    }

    private static class TestMcpClient extends McpClient {

        private TestMcpClient(String instructions) {
            this.setInstructions(instructions);
        }

        @Override
        public Map<String, Object> toolsCall(String name, Map<String, Object> arguments, McpDimension dimension) {
            return Collections.singletonMap("content", Collections.emptyList());
        }
    }
}
