package ai.open.right.integration.impl;

import ai.open.right.ObjectBuilder;
import ai.open.right.context.RedirectContext;
import ai.open.right.integration.RightConfig;
import ai.open.right.netty.chat.distribute.NettyRequest;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.WorkflowTaskWrap;
import ai.open.right.workflow.flow.llm.LLMQuery;
import ai.open.right.workflow.flow.llm.LLMQueryDelegate;
import ai.open.right.workflow.flow.llm.MessageDelegate;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.SegmentDelegate;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.flow.script.ScriptSegment;
import ai.open.right.workflow.notify.Notifier;
import ai.open.right.workflow.notify.NothingWriteBack;
import ai.open.right.workflow.notify.impl.LocalhostNotifier;
import ai.open.right.workflow.sync.SyncWorkflowTask;
import org.junit.jupiter.api.Test;

import java.util.HashMap;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

class RightTaskInternalPropagationTest {

    @Test
    void internalFlagIsRecognizedAcrossWorkflowWrappers() throws Exception {
        RightConfig config = RightConfig.builder()
                .query("query")
                .biz("biz")
                .trace("trace")
                .workflow("workflow")
                .metadata(new HashMap<>())
                .build();
        RightServiceImpl.RightTask rightTask = new RightServiceImpl.RightTask(config, 1000);

        WorkflowTask wrappedTask = new WorkflowTaskWrap(rightTask);
        LLMQuery query = new LLMQueryDelegate(rightTask, "workflow", Notifier.ENDPOINT);
        MessageDelegate message = new MessageDelegate(query);
        Segment segment = new SegmentDelegate(rightTask);
        ScriptSegment scriptSegment = new ScriptSegment(segment, null);
        LocalhostNotifier.WorkflowTaskImpl localhostTask = new LocalhostNotifier.WorkflowTaskImpl(segment, new NothingWriteBack());
        SyncWorkflowTask syncTask = new SyncWorkflowTask(rightTask, null, 1000);
        NettyRequest nettyRequest = new NettyRequest();
        nettyRequest.setMetadata(new HashMap<>(rightTask.getMetadata()));

        List<Map<String, Object>> metadataMaps = List.of(
                rightTask.getMetadata(), wrappedTask.getMetadata(), query.getMetadata(), message.getMetadata(),
                segment.getMetadata(), scriptSegment.getMetadata(), localhostTask.getMetadata(),
                syncTask.getMetadata(), nettyRequest.getMetadata());
        assertTrue(rightTask.isFromInternal());
        assertTrue(wrappedTask.isFromInternal());
        assertTrue(query.isFromInternal());
        assertTrue(message.isFromInternal());
        assertTrue(segment.isFromInternal());
        assertTrue(scriptSegment.isFromInternal());
        assertTrue(localhostTask.isFromInternal());
        assertTrue(syncTask.isFromInternal());
        assertTrue(nettyRequest.isFromInternal());
        assertFalse(RedirectContext.EMPTY.isFromInternal());

        metadataMaps.forEach(metadata -> metadata.remove(RightServiceImpl.RightTask.KEY));
        assertFalse(rightTask.isFromInternal());
        assertFalse(wrappedTask.isFromInternal());
        assertFalse(query.isFromInternal());
        assertFalse(message.isFromInternal());
        assertFalse(segment.isFromInternal());
        assertFalse(scriptSegment.isFromInternal());
        assertFalse(localhostTask.isFromInternal());
        assertFalse(syncTask.isFromInternal());
        assertFalse(nettyRequest.isFromInternal());
    }

    @Test
    void funMergeFlagIsReadFromMetadataAcrossAllWorkflowWrappers() throws Exception {
        RightConfig config = RightConfig.builder()
                .query("query")
                .biz("biz")
                .trace("trace")
                .workflow("workflow")
                .metadata(new HashMap<>())
                .build();
        RightServiceImpl.RightTask rightTask = new RightServiceImpl.RightTask(config, 1000);
        WorkflowTask wrappedTask = new WorkflowTaskWrap(rightTask);
        LLMQuery query = new LLMQueryDelegate(rightTask, "workflow", Notifier.ENDPOINT);
        MessageDelegate message = new MessageDelegate(query);
        Segment segment = new SegmentDelegate(rightTask);
        ScriptSegment scriptSegment = new ScriptSegment(segment, null);
        LocalhostNotifier.WorkflowTaskImpl localhostTask = new LocalhostNotifier.WorkflowTaskImpl(segment, new NothingWriteBack());
        SyncWorkflowTask syncTask = new SyncWorkflowTask(rightTask, null, 1000);
        NettyRequest nettyRequest = new NettyRequest();
        nettyRequest.setMetadata(new HashMap<>(rightTask.getMetadata()));

        List<Map<String, Object>> metadataMaps = List.of(
                rightTask.getMetadata(), wrappedTask.getMetadata(), query.getMetadata(), message.getMetadata(),
                segment.getMetadata(), scriptSegment.getMetadata(), localhostTask.getMetadata(),
                syncTask.getMetadata(), nettyRequest.getMetadata());
        assertFalse(rightTask.isFromFunMerge());
        assertFalse(wrappedTask.isFromFunMerge());
        assertFalse(query.isFromFunMerge());
        assertFalse(message.isFromFunMerge());
        assertFalse(segment.isFromFunMerge());
        assertFalse(scriptSegment.isFromFunMerge());
        assertFalse(localhostTask.isFromFunMerge());
        assertFalse(syncTask.isFromFunMerge());
        assertFalse(nettyRequest.isFromFunMerge());
        assertFalse(RedirectContext.EMPTY.isFromFunMerge());

        metadataMaps.forEach(metadata -> metadata.put(ProviderRequestService.KEY_FUN_MERGE, true));
        assertTrue(rightTask.isFromFunMerge());
        assertTrue(wrappedTask.isFromFunMerge());
        assertTrue(query.isFromFunMerge());
        assertTrue(message.isFromFunMerge());
        assertTrue(segment.isFromFunMerge());
        assertTrue(scriptSegment.isFromFunMerge());
        assertTrue(localhostTask.isFromFunMerge());
        assertTrue(syncTask.isFromFunMerge());
        assertTrue(nettyRequest.isFromFunMerge());
        assertFalse(RedirectContext.EMPTY.isFromFunMerge());

        metadataMaps.forEach(metadata -> metadata.remove(ProviderRequestService.KEY_FUN_MERGE));
        assertFalse(rightTask.isFromFunMerge());
        assertFalse(wrappedTask.isFromFunMerge());
        assertFalse(query.isFromFunMerge());
        assertFalse(message.isFromFunMerge());
        assertFalse(segment.isFromFunMerge());
        assertFalse(scriptSegment.isFromFunMerge());
        assertFalse(localhostTask.isFromFunMerge());
        assertFalse(syncTask.isFromFunMerge());
        assertFalse(nettyRequest.isFromFunMerge());
    }
}
