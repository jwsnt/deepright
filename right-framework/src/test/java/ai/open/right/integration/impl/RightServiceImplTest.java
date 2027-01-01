package ai.open.right.integration.impl;

import ai.open.right.ObjectBuilder;
import ai.open.right.context.UserContext;
import ai.open.right.integration.RightConfig;
import ai.open.right.protocol.Protocol;
import ai.open.right.trace.TraceService;
import ai.open.right.workflow.flow.Workflow;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.SegmentUsage;
import ai.open.right.workflow.sync.SyncWriteBack;
import org.easymock.EasyMock;
import org.junit.Assert;
import org.junit.Test;
import org.junit.jupiter.api.Assertions;

import java.util.HashMap;
import java.util.Map;

public class RightServiceImplTest {

    @Test
    public void test() throws Exception {
        Map<String, Object> metadata = new HashMap<>();
        UserContext userContext = ObjectBuilder.buildEmpty();
        RightConfig rightConfig = RightConfig.builder()
                .query("Query")
                .biz("Biz")
                .trace("Trace")
                .chat("Chat")
                .timeout(10000)
                .conversation("Conversation")
                .userContext(userContext)
                .upstream("Upstream")
                .notifier("Notifier")
                .protocol("Protocol")
                .metadata(metadata)
                .workflow("Workflow")
                .build();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        EasyMock.expect(traceService.getTrace("Trace")).andReturn("Trace").anyTimes();
        EasyMock.replay(traceService);
        RightServiceImpl rightService = new RightServiceImpl();
        rightService.setTraceService(traceService);
        rightService.setWorkflow(new Workflow() {

            @Override
            public void async(WorkflowTask workTask) throws Exception {
                this.sync(workTask);
            }

            @Override
            public void sync(WorkflowTask workTask) throws Exception {
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }
        });
        SyncWriteBack content = rightService.get(rightConfig);
        Assert.assertEquals("UNKNOWN", content.get());
        EasyMock.verify(traceService);
    }

    @Test
    public void testGetWithTimeout() throws Exception {
        Map<String, Object> metadata = new HashMap<>();
        UserContext userContext = ObjectBuilder.buildEmpty();
        RightConfig rightConfig = RightConfig.builder()
                .query("Query")
                .biz("Biz")
                .trace("Trace")
                .chat("Chat")
                .timeout(10000)
                .conversation("Conversation")
                .userContext(userContext)
                .upstream("Upstream")
                .notifier("Notifier")
                .protocol("Protocol")
                .metadata(metadata)
                .workflow("Workflow")
                .build();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        EasyMock.expect(traceService.getTrace("Trace")).andReturn("Trace").anyTimes();
        EasyMock.replay(traceService);
        RightServiceImpl rightService = new RightServiceImpl();
        rightService.setTraceService(traceService);
        rightService.setWorkflow(new Workflow() {

            @Override
            public void async(WorkflowTask workTask) throws Exception {
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }

            @Override
            public void sync(WorkflowTask workTask) throws Exception {
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }

        });
        SyncWriteBack content = rightService.get(rightConfig);
        Assert.assertEquals("UNKNOWN", content.get());
        EasyMock.verify(traceService);
    }

    @Test
    public void testGetWithIsCancel() throws Exception {
        Map<String, Object> metadata = new HashMap<>();
        UserContext userContext = ObjectBuilder.buildEmpty();
        RightConfig rightConfig = RightConfig.builder()
                .query("Query")
                .biz("Biz")
                .trace("Trace")
                .chat("Chat")
                .timeout(10000)
                .conversation("Conversation")
                .userContext(userContext)
                .upstream("Upstream")
                .notifier("Notifier")
                .protocol("Protocol")
                .metadata(metadata)
                .workflow("Workflow")
                .build();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        EasyMock.expect(traceService.getTrace("Trace")).andReturn("Trace").anyTimes();
        EasyMock.replay(traceService);
        RightServiceImpl rightService = new RightServiceImpl();
        rightService.setTraceService(traceService);
        rightService.setWorkflow(new Workflow() {

            @Override
            public void async(WorkflowTask workTask) throws Exception {
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }

            @Override
            public void sync(WorkflowTask workTask) throws Exception {
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }
        });
        SyncWriteBack content = rightService.get(rightConfig);
        EasyMock.verify(traceService);
    }

    @Test
    public void testGetThrowsTimeout() throws Exception {
        Map<String, Object> metadata = new HashMap<>();
        UserContext userContext = ObjectBuilder.buildEmpty();
        RightConfig rightConfig = RightConfig.builder()
                .query("Query")
                .biz("Biz")
                .trace("Trace")
                .chat("Chat")
                .timeout(1)
                .conversation("Conversation")
                .userContext(userContext)
                .upstream("Upstream")
                .notifier("Notifier")
                .protocol("Protocol")
                .metadata(metadata)
                .workflow("Workflow")
                .build();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        EasyMock.expect(traceService.getTrace("Trace")).andReturn("Trace").anyTimes();
        EasyMock.replay(traceService);
        RightServiceImpl rightService = new RightServiceImpl();
        rightService.setTraceService(traceService);
        rightService.setWorkflow(new Workflow() {

            @Override
            public void async(WorkflowTask workTask) throws Exception {
                Thread.sleep(100);
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }

            @Override
            public void sync(WorkflowTask workTask) throws Exception {
                Thread.sleep(100);
                Segment segment = ObjectBuilder.buildSegment();
                segment.setUsage(new SegmentUsage());
                workTask.writeBack(segment);
            }
        });
        SyncWriteBack content = rightService.get(rightConfig);
        try {
            content.get();
        } finally {
            EasyMock.verify(traceService);
        }
    }

    @org.junit.jupiter.api.Test
    public void testInitConfig() throws Exception {
        RightServiceImpl.InitConfig initConfig = new RightServiceImpl.InitConfig();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        Workflow workflow = EasyMock.createMock(Workflow.class);
        initConfig.setTraceService(traceService);
        initConfig.setWorkflow(workflow);
        initConfig.setTimeout(1000);
        ai.open.right.integration.RightService rightService = initConfig.rightService();
        Assertions.assertTrue(rightService instanceof RightServiceImpl);
        Assertions.assertEquals(traceService, ((RightServiceImpl) rightService).getTraceService());
        Assertions.assertEquals(workflow, ((RightServiceImpl) rightService).getWorkflow());
        Assertions.assertEquals(Integer.valueOf(1000), ((RightServiceImpl) rightService).getTimeout());
    }

    @org.junit.jupiter.api.Test
    public void testGetNullConfig() throws Exception {
        RightServiceImpl rightService = new RightServiceImpl();
        Assertions.assertThrows(Exception.class, () -> rightService.get(null));
    }

    @org.junit.jupiter.api.Test
    public void testRightFutureGetException() throws Exception {
        RightServiceImpl.RightTask rightFuture = new RightServiceImpl.RightTask(buildValidConfig(), 1000);
        // 模拟 super.get() 抛出异常（非 2xx 状态码触发 WorkflowException）
        Segment segment = ObjectBuilder.buildSegment(500);
        segment.reset(true, 0);
        rightFuture.writeBack(segment);
        Assertions.assertThrows(ai.open.right.WorkflowException.class, () -> rightFuture.get());
    }

    @org.junit.jupiter.api.Test
    public void testRightFutureGetWithTimeoutLog() throws Exception {
        RightServiceImpl.RightTask rightFuture = new RightServiceImpl.RightTask(buildValidConfig(), 1000);
        Segment segment = ObjectBuilder.buildSegment(200);
        segment.setContent("result");
        segment.reset(true, 0);
        rightFuture.writeBack(segment);
        String result = rightFuture.get();
        Assertions.assertEquals("result", result);
    }

    @org.junit.jupiter.api.Test
    public void testRightAdditional() {
        RightServiceImpl service = new RightServiceImpl();
        org.junit.jupiter.api.Assertions.assertNotNull(service);
    }

    @org.junit.jupiter.api.Test
    public void testBuildRightFuture() throws Exception {
        RightServiceImpl service = new RightServiceImpl();
        service.setTimeout(5000);
        RightConfig config = buildValidConfig();
        RightServiceImpl.RightTask future = service.buildWorkTask(config);
        org.junit.jupiter.api.Assertions.assertNotNull(future);
    }

    @org.junit.jupiter.api.Test
    public void testRightTaskDefaultsEmptyProtocolToChat() throws Exception {
        RightConfig missingProtocol = buildValidConfig();
        RightServiceImpl.RightTask missingProtocolTask = new RightServiceImpl.RightTask(missingProtocol, 1000);
        Assertions.assertEquals(Protocol.CHAT, missingProtocolTask.getProtocol());

        RightConfig emptyProtocol = buildValidConfig();
        emptyProtocol.setProtocol("");
        RightServiceImpl.RightTask emptyProtocolTask = new RightServiceImpl.RightTask(emptyProtocol, 1000);
        Assertions.assertEquals(Protocol.CHAT, emptyProtocolTask.getProtocol());
    }

    @org.junit.jupiter.api.Test
    public void testRightTaskPreservesConfiguredProtocol() throws Exception {
        RightConfig config = buildValidConfig();
        config.setProtocol("custom-protocol");

        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config, 1000);

        Assertions.assertEquals("custom-protocol", task.getProtocol());
    }

    @org.junit.jupiter.api.Test
    public void testRightTaskGetConsuming() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(buildValidConfig(), 1000);

        Assertions.assertNotNull(task.getConsuming());
        Assertions.assertTrue(task.getConsuming() >= 0L);
    }

    private RightConfig buildValidConfig() {
        return RightConfig.builder()
                .query("query")
                .biz("biz")
                .trace("trace")
                .chat("chat")
                .workflow("workflow")
                .userContext(ObjectBuilder.buildEmpty())
                .metadata(new HashMap<>())
                .build();
    }


    @org.junit.jupiter.api.Test
    public void testRightServiceImplMoreGettersSetters() {
        RightServiceImpl service = new RightServiceImpl();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        Workflow workflow = EasyMock.createMock(Workflow.class);
        service.setTraceService(traceService);
        service.setWorkflow(workflow);
        service.setTimeout(100);

        Assert.assertEquals(traceService, service.getTraceService());
        Assert.assertEquals(workflow, service.getWorkflow());
        Assert.assertEquals(Integer.valueOf(100), service.getTimeout());
    }

    @org.junit.jupiter.api.Test
    public void testInitConfigMoreGettersSetters() {
        RightServiceImpl.InitConfig config = new RightServiceImpl.InitConfig();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        Workflow workflow = EasyMock.createMock(Workflow.class);
        config.setTraceService(traceService);
        config.setWorkflow(workflow);
        config.setTimeout(200);

        Assert.assertEquals(traceService, config.getTraceService());
        Assert.assertEquals(workflow, config.getWorkflow());
        Assert.assertEquals(Integer.valueOf(200), config.getTimeout());
    }

    @org.junit.jupiter.api.Test
    public void testRightServiceGetWorkflowException() throws Exception {
        RightServiceImpl service = new RightServiceImpl();
        TraceService traceService = EasyMock.createMock(TraceService.class);
        EasyMock.expect(traceService.getTrace(EasyMock.anyString())).andReturn("trace").anyTimes();
        Workflow workflow = EasyMock.createMock(Workflow.class);
        workflow.async(EasyMock.anyObject());
        EasyMock.expectLastCall().andThrow(new RuntimeException("workflow failure"));
        EasyMock.replay(traceService, workflow);

        service.setTraceService(traceService);
        service.setWorkflow(workflow);

        RightConfig config = buildValidConfig();
        Assertions.assertThrows(RuntimeException.class, () -> service.get(config));
    }
}
