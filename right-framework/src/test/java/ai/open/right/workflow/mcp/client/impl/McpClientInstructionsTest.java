package ai.open.right.workflow.mcp.client.impl;

import ai.open.right.listener.Event;
import ai.open.right.listener.EventListenerService;
import ai.open.right.workflow.mcp.client.McpClient;
import ai.open.right.workflow.mcp.client.McpClientService;
import ai.open.right.workflow.mcp.client.McpRuntime;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import org.apache.commons.pool2.BasePooledObjectFactory;
import org.apache.commons.pool2.PooledObject;
import org.apache.commons.pool2.impl.DefaultPooledObject;
import org.apache.commons.pool2.impl.GenericObjectPool;
import org.apache.commons.pool2.impl.GenericObjectPoolConfig;
import org.easymock.EasyMock;
import org.junit.Assert;
import org.junit.Test;

import java.util.Arrays;
import java.util.Collections;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.AbstractExecutorService;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;

public class McpClientInstructionsTest {

    @Test
    public void instructionsForClientReturnsValueWithoutListener() throws Exception {
        String clientName = "instructions-client";
        McpDimension dimension = McpDimension.builder().build();
        McpClient mcpClient = EasyMock.createMock(McpClient.class);
        EasyMock.expect(mcpClient.check()).andReturn(mcpClient).once();
        EasyMock.expect(mcpClient.instructions(EasyMock.same(dimension)))
                .andReturn("server instructions").once();
        mcpClient.close();
        EasyMock.expectLastCall().anyTimes();
        EasyMock.replay(mcpClient);

        ExecutorService executor = Executors.newSingleThreadExecutor();
        McpClientServiceImpl service = serviceWithClient(clientName, mcpClient, executor);
        try {
            Assert.assertEquals("server instructions", service.instructions(clientName, null, dimension));
        } finally {
            service.destroy();
            executor.shutdownNow();
        }
        EasyMock.verify(mcpClient);
    }

    @Test
    public void instructionsForClientNotifiesListener() throws Exception {
        String clientName = "instructions-client";
        McpDimension dimension = McpDimension.builder().build();
        McpClient mcpClient = EasyMock.createMock(McpClient.class);
        EasyMock.expect(mcpClient.check()).andReturn(mcpClient).once();
        EasyMock.expect(mcpClient.instructions(EasyMock.same(dimension)))
                .andReturn("server instructions").once();
        mcpClient.close();
        EasyMock.expectLastCall().anyTimes();
        EasyMock.replay(mcpClient);

        EventListenerService eventListener = EasyMock.createMock(EventListenerService.class);
        eventListener.listen(EasyMock.anyObject(Event.class));
        EasyMock.expectLastCall().once();
        EasyMock.replay(eventListener);

        ExecutorService executor = Executors.newSingleThreadExecutor();
        McpClientServiceImpl service = serviceWithClient(clientName, mcpClient, executor);
        service.setEventListener(eventListener);
        try {
            Assert.assertEquals("server instructions", service.instructions(clientName, null, dimension));
        } finally {
            service.destroy();
            executor.shutdownNow();
        }
        EasyMock.verify(mcpClient, eventListener);
    }

    @Test(expected = IllegalArgumentException.class)
    public void instructionsForClientRejectsBlankClientName() throws Exception {
        new McpClientServiceImpl().instructions(" ", null, McpDimension.builder().build());
    }

    @Test(expected = IllegalArgumentException.class)
    public void instructionsForClientRejectsUnknownClient() throws Exception {
        new McpClientServiceImpl().instructions("unknown", null, McpDimension.builder().build());
    }

    @Test
    public void instructionsForClientTimeoutCancelsFutureAndRethrows() throws Exception {
        String clientName = "timeout-client";
        AtomicBoolean cancelled = new AtomicBoolean();
        McpClientServiceImpl service = serviceWithClient(
                clientName,
                EasyMock.createNiceMock(McpClient.class),
                new TimeoutExecutor(cancelled));

        try {
            service.instructions(clientName, null, McpDimension.builder().build());
            Assert.fail("Expected instructions timeout");
        } catch (TimeoutException expected) {
            Assert.assertTrue(cancelled.get());
        } finally {
            service.destroy();
        }
    }

    @Test
    public void allInstructionsSortsClientsFiltersEmptyValuesAndContinuesAfterFailure() throws Exception {
        McpRuntime runtime = McpRuntime.builder().build();
        McpDimension dimension = McpDimension.builder().build();
        McpClientService mcpClientService = EasyMock.strictMock(McpClientService.class);
        EasyMock.expect(mcpClientService.instructions("a", runtime, dimension)).andReturn("A");
        EasyMock.expect(mcpClientService.instructions("b", runtime, dimension)).andReturn("");
        EasyMock.expect(mcpClientService.instructions("c", runtime, dimension)).andReturn(null);
        EasyMock.expect(mcpClientService.instructions("d", runtime, dimension)).andThrow(new Exception("offline"));
        EasyMock.expect(mcpClientService.instructions("e", runtime, dimension)).andReturn(" ");
        EasyMock.expect(mcpClientService.instructions("f", runtime, dimension)).andReturn("F");
        EasyMock.replay(mcpClientService);

        Set<String> clients = new HashSet<>(Arrays.asList("f", "d", "b", "e", "c", "a"));
        McpClientServiceImpl.ClientInstructionsCallable callable = new McpClientServiceImpl.ClientInstructionsCallable(
                mcpClientService, runtime, dimension, clients);

        Map<String, String> result = callable.call();

        Assert.assertEquals(new LinkedHashSet<>(Arrays.asList("a", "e", "f")), result.keySet());
        Assert.assertEquals("A", result.get("a"));
        Assert.assertEquals(" ", result.get("e"));
        Assert.assertEquals("F", result.get("f"));
        EasyMock.verify(mcpClientService);
    }

    @Test
    public void allInstructionsWithNoClientsReturnsEmptyMap() throws Exception {
        McpClientService mcpClientService = EasyMock.strictMock(McpClientService.class);
        EasyMock.replay(mcpClientService);

        McpClientServiceImpl.ClientInstructionsCallable callable = new McpClientServiceImpl.ClientInstructionsCallable(
                mcpClientService, null, null, Collections.emptySet());

        Assert.assertTrue(callable.call().isEmpty());
        EasyMock.verify(mcpClientService);
    }

    @Test
    public void allInstructionsUsesCacheUntilWriteExpiry() throws Exception {
        AtomicInteger requests = new AtomicInteger();
        McpClientServiceImpl service = new McpClientServiceImpl() {
            @Override
            public String instructions(String client, McpRuntime runtime, McpDimension dimension) {
                return "instruction-" + requests.incrementAndGet();
            }
        };
        service.setExpired(500);
        service.init();
        service.getClients().put("client", null);
        McpRuntime runtime = McpRuntime.builder().build();
        McpDimension dimension = McpDimension.builder().build();

        Map<String, String> first = service.instructions(runtime, dimension);
        Map<String, String> cached = service.instructions(runtime, dimension);

        Assert.assertEquals("instruction-1", first.get("client"));
        Assert.assertSame(first, cached);
        Assert.assertEquals(1, requests.get());

        Thread.sleep(650);
        Map<String, String> refreshed = service.instructions(runtime, dimension);

        Assert.assertEquals("instruction-2", refreshed.get("client"));
        Assert.assertEquals(2, requests.get());
    }

    private static McpClientServiceImpl serviceWithClient(String clientName, McpClient mcpClient, ExecutorService executor) {
        McpClientServiceImpl service = new McpClientServiceImpl();
        service.setBorrow(1000);
        service.setExecutorService(executor);

        GenericObjectPoolConfig<McpClient> poolConfig = new GenericObjectPoolConfig<>();
        poolConfig.setMaxTotal(1);
        poolConfig.setMaxIdle(1);
        GenericObjectPool<McpClient> pool = new GenericObjectPool<>(new BasePooledObjectFactory<McpClient>() {
            @Override
            public McpClient create() {
                return mcpClient;
            }

            @Override
            public PooledObject<McpClient> wrap(McpClient client) {
                return new DefaultPooledObject<>(client);
            }
        }, poolConfig);
        service.getClients().put(clientName, McpClientServiceImpl.McpConfig.builder()
                .client(pool)
                .timeout(1000)
                .build());
        return service;
    }

    private static class TimeoutExecutor extends AbstractExecutorService {

        private final AtomicBoolean cancelled;

        private TimeoutExecutor(AtomicBoolean cancelled) {
            this.cancelled = cancelled;
        }

        @Override
        public <T> Future<T> submit(Callable<T> task) {
            return new Future<T>() {
                @Override
                public boolean cancel(boolean mayInterruptIfRunning) {
                    cancelled.set(true);
                    return true;
                }

                @Override
                public boolean isCancelled() {
                    return cancelled.get();
                }

                @Override
                public boolean isDone() {
                    return false;
                }

                @Override
                public T get() {
                    throw new UnsupportedOperationException();
                }

                @Override
                public T get(long timeout, TimeUnit unit) throws TimeoutException {
                    throw new TimeoutException("simulated timeout");
                }
            };
        }

        @Override
        public void shutdown() { }

        @Override
        public java.util.List<Runnable> shutdownNow() {
            return Collections.emptyList();
        }

        @Override
        public boolean isShutdown() {
            return false;
        }

        @Override
        public boolean isTerminated() {
            return false;
        }

        @Override
        public boolean awaitTermination(long timeout, TimeUnit unit) {
            return false;
        }

        @Override
        public void execute(Runnable command) { }
    }
}
