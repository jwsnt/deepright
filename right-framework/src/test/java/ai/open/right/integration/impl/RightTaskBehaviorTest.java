package ai.open.right.integration.impl;

import ai.open.right.ObjectBuilder;
import ai.open.right.WorkflowException;
import ai.open.right.context.RedirectContext;
import ai.open.right.context.UserContext;
import ai.open.right.integration.RightConfig;
import ai.open.right.protocol.ProtocolCode;
import ai.open.right.protocol.Protocol;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.flow.llm.store.history.History;
import ai.open.right.workflow.flow.media.MediaContext;
import ai.open.right.workflow.notify.Notifier;
import ai.open.right.workflow.notify.NotifierWriteBack;
import org.easymock.EasyMock;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.*;

class RightTaskBehaviorTest {

    private RightConfig config() {
        return RightConfig.builder()
                .query("original query")
                .biz("biz")
                .trace("trace")
                .workflow("workflow")
                .userContext(ObjectBuilder.buildEmpty())
                .metadata(new HashMap<>())
                .build();
    }

    @Test
    void constructorAppliesDefaultsAndRetainsOriginalQuery() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config(), 3000);

        assertEquals(Protocol.CHAT, task.getProtocol());
        assertEquals(Notifier.ENDPOINT, task.getNotifier());
        assertEquals(String.valueOf(task.getCreated()), task.getConversation());
        assertEquals(String.valueOf(task.getCreated()), task.getChat());
        assertEquals("original query", task.getOriginal());
        assertEquals("original query", task.getPrevious());
        assertEquals("original query", task.getInitial());
        assertEquals("biz-" + task.getChat() + "-UNKNOWN", task.getDimension());
        assertTrue(task.isFromInternal());
        assertTrue(task.containMetadata(RightServiceImpl.RightTask.KEY));
        assertTrue(task.isEntry());
        assertEquals(Integer.valueOf(3000), task.getTimeout());
    }

    @Test
    void setUserContextDelegatesToRightConfig() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config(), 3000);
        UserContext userContext = UserContext.builder().language("en").build();

        task.setUserContext(userContext);

        assertSame(userContext, task.getUserContext());
        assertSame(userContext, task.getRightConfig().getUserContext());
    }

    @Test
    void configValuesOverrideDefaultsAndWorkflowFieldsCanBeUpdated() throws Exception {
        RightConfig config = config();
        config.setConversation("conversation");
        config.setChat("chat");
        config.setProtocol("protocol");
        config.setNotifier("notifier");
        config.setTimeout(1200);
        config.setUpstream("upstream");
        config.setTakeover("takeover");
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config, 3000);

        assertEquals("conversation", task.getConversation());
        assertEquals("chat", task.getChat());
        assertEquals("protocol", task.getProtocol());
        assertEquals("notifier", task.getNotifier());
        assertEquals(Integer.valueOf(1200), task.getTimeout());
        assertFalse(task.isEntry());
        task.getRightConfig().setConversation("conversation-2");
        task.setChat("chat-2");
        task.setBiz("biz-2");
        task.setTrace("trace-2");
        task.setWorkflow("workflow-2");
        task.setNotifier("notifier-2");
        task.setProtocol("protocol-2");
        task.setUpstream(null);
        task.setTakeover("takeover-2");
        assertEquals("conversation-2", task.getConversation());
        assertEquals("chat-2", task.getChat());
        assertEquals("biz-2", task.getBiz());
        assertEquals("trace-2", task.getTrace());
        assertEquals("workflow-2", task.getWorkflow());
        assertEquals("notifier-2", task.getNotifier());
        assertEquals("protocol-2", task.getProtocol());
        assertNull(task.getUpstream());
        assertEquals("takeover-2", task.getTakeover());
    }

    @Test
    void metadataQueryAndProviderOperationsDelegateToConfig() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config(), 3000);
        task.putMetadata("key", "value");
        assertEquals("value", task.getMetadata("key", String.class));
        assertTrue(task.containMetadata("key"));
        assertEquals("value", task.delMetadata("key", String.class));
        assertFalse(task.containMetadata("key"));
        assertNull(task.getMetadata("absent", String.class));
        task.setProviderAndToken("provider", "token");
        assertEquals("provider", task.getMetadata().get(ProviderRequestService.KEY_PROVIDER));
        assertEquals("token", task.getMetadata().get(ProviderRequestService.KEY_INTERNAL + ProviderRequestService.KEY_TOKEN));

        task.markQuery();
        task.setQuery("changed");
        task.resetQuery();
        assertEquals("original query", task.getQuery());
        task.emptyQuery();
        assertNull(task.getQuery());
        task.setObjectQuery(Map.of("key", "object-value"));
        assertEquals("object-value", task.getObjectQuery(Map.class).get("key"));
    }

    @Test
    void tracksHistoriesMediaAndDeepness() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config(), 3000);
        assertFalse(task.containHistories());
        List<History> histories = new ArrayList<>(List.of(new History()));
        task.setHistories(histories);
        assertTrue(task.containHistories());
        List<History> replacement = new ArrayList<>(List.of(new History(), new History()));
        task.addHistories(replacement);
        assertNotSame(replacement, task.getHistories());
        assertEquals(replacement, task.getHistories());

        MediaContext media = new MediaContext();
        task.addMediaContext(media);
        assertSame(media, task.getMediaContext().get(0));
        List<MediaContext> mediaList = new ArrayList<>();
        task.setMediaContext(mediaList);
        task.addMediaContext(media);
        assertSame(mediaList, task.getMediaContext());
        assertSame(media, task.getMediaContext().get(0));

        assertNull(task.getDeepness());
        assertSame(task, task.incrDeepness());
        assertEquals(RedirectContext.DEEPNESS, task.getDeepness());
        task.incrDeepness();
        assertEquals(Integer.valueOf(2), task.getDeepness());
        assertFalse(task.isEntry());
        task.setDeepness(null);
        task.putMetadata(ProviderRequestService.KEY_FUN_FETCH, true);
        assertTrue(task.isFromFunCall());
        assertFalse(task.isEntry());
        task.putMetadata(ProviderRequestService.KEY_FUN_FETCH, false);
        task.setUpstream("parent");
        assertFalse(task.isEntry());
    }

    @Test
    void funCallAndChatTrackLifecycle() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config(), 3000);
        assertFalse(task.containFunCallTrack());
        assertFalse(task.containChatTrack());
        task.beginFunCallTrack("track");
        assertEquals("track", task.getFunCallTrack());
        assertTrue(task.containFunCallTrack());
        task.closeFunCallTrack();
        assertFalse(task.containFunCallTrack());
        task.beginFunCallTrack();
        assertNotNull(task.getFunCallTrack());
        task.beginChatTrack();
        assertTrue(task.containChatTrack());
    }

    @Test
    void sourceWritesBackForDefaultMcpAndDelegatesForExplicitNotifier() throws Exception {
        RightServiceImpl.RightTask mcpTask = new RightServiceImpl.RightTask(config(), 3000);
        Segment result = ObjectBuilder.buildSegment();
        result.setContent("mcp result");
        result.reset(true, 0);
        mcpTask.writeSource(result);
        assertEquals("mcp result", mcpTask.get());

        NotifierWriteBack writeBack = EasyMock.createMock(NotifierWriteBack.class);
        Segment forwarded = ObjectBuilder.buildSegment();
        writeBack.writeSource(forwarded);
        EasyMock.expectLastCall().once();
        EasyMock.replay(writeBack);
        RightConfig a2aConfig = config();
        a2aConfig.setNotifierWriteBack(writeBack);
        RightServiceImpl.RightTask a2aTask = new RightServiceImpl.RightTask(a2aConfig, 3000);
        a2aTask.writeSource(forwarded);
        EasyMock.verify(writeBack);
    }

    @Test
    void sourceSuppressesTakeoverCodesForInternalTasks() throws Exception {
        NotifierWriteBack writeBack = EasyMock.createMock(NotifierWriteBack.class);
        EasyMock.replay(writeBack);
        RightConfig config = config();
        config.setNotifierWriteBack(writeBack);
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config, 3000);
        Segment takeover = ObjectBuilder.buildSegment(Segment.SegmentConfig.builder().code(ProtocolCode.I001).build());

        assertDoesNotThrow(() -> task.writeSource(takeover));

        EasyMock.verify(writeBack);
    }

    @Test
    void checkerRejectsMissingRequiredWorkflowFields() {
        RightServiceImpl service = new RightServiceImpl();
        RightConfig missingWorkflow = config();
        missingWorkflow.setWorkflow(" ");
        assertThrows(IllegalArgumentException.class, () -> service.buildWorkTask(missingWorkflow));
    }

    @Test
    void syncWriteBackClosesAndChecksTheDefaultWriteBack() throws Exception {
        RightServiceImpl.RightTask task = new RightServiceImpl.RightTask(config(), 3000);
        assertFalse(task.isClosed());
        task.close();
        assertTrue(task.isClosed());
        assertThrows(WorkflowException.class, task::checkClosed);
        task.ignoreClosed();
        assertDoesNotThrow(task::checkClosed);
    }
}
