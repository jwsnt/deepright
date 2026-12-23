package ai.deepright.llm.notifier;

import ai.deepright.feature.FeatureField;
import ai.open.right.context.RedirectContext;
import ai.open.right.integration.impl.RightServiceImpl;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.notify.NotifierWriteBack;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;

import java.util.HashMap;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.*;
import static org.mockito.ArgumentMatchers.anyMap;

class MultiSourceNotifierInternalTest {

    private static class RecordingNotifier extends MultiSourceNotifier {
        private int rewriteCount;
        private String rewrittenContent;

        @Override
        protected void rewriteSegment(String segment, RedirectContext redirectContext, NotifierWriteBack notifierWriteBack, java.util.List<ai.open.right.workflow.flow.media.MediaContext> mediaContext) {
            rewriteCount++;
            rewrittenContent = segment;
        }
    }

    @Test
    void internalSegmentsSkipFilteringAndAreWrittenAsIs() throws Exception {
        RecordingNotifier notifier = new RecordingNotifier();
        Segment segment = mock(Segment.class);
        Map<String, Object> metadata = new HashMap<>();
        metadata.put(RightServiceImpl.RightTask.KEY, true);
        when(segment.isFromInternal()).thenReturn(true);
        when(segment.getMetadata()).thenReturn(metadata);
        when(segment.getSilent()).thenReturn(false);
        NotifierWriteBack writeBack = mock(NotifierWriteBack.class);

        notifier.notify(segment, RedirectContext.EMPTY, writeBack, null);

        verify(writeBack).writeSource(segment);
        verify(segment, never()).copyWithId();
        verify(segment, never()).mark();
        assertEquals(0, notifier.rewriteCount);
    }

    @Test
    void externalSegmentsAreCopiedFilteredMarkedAndWritten() throws Exception {
        RecordingNotifier notifier = new RecordingNotifier();
        Segment original = mock(Segment.class);
        Segment filtered = mock(Segment.class);
        Map<String, Object> originalMetadata = new HashMap<>();
        originalMetadata.put(FeatureField.KEY_AGENTID, "agent-1");
        originalMetadata.put("unrelated", "remove-me");
        Map<String, Object> copiedMetadata = new HashMap<>();
        when(original.isFromInternal()).thenReturn(false);
        when(original.getMetadata()).thenReturn(originalMetadata);
        when(original.copyWithId()).thenReturn(filtered);
        when(filtered.getMetadata()).thenReturn(copiedMetadata);
        when(filtered.getSilent()).thenReturn(false);
        doAnswer(invocation -> {
            copiedMetadata.putAll(invocation.getArgument(0));
            return null;
        }).when(filtered).putMetadata(anyMap());
        when(original.getContent()).thenReturn("content");
        NotifierWriteBack writeBack = mock(NotifierWriteBack.class);

        notifier.notify(original, RedirectContext.EMPTY, writeBack, null);

        verify(writeBack).writeSource(filtered);
        verify(original).mark();
        assertEquals(Map.of(FeatureField.KEY_AGENTID, "agent-1"), copiedMetadata);
        assertFalse(originalMetadata.containsKey(RightServiceImpl.RightTask.KEY));
        assertEquals(1, notifier.rewriteCount);
        assertEquals("content", notifier.rewrittenContent);
    }
}
