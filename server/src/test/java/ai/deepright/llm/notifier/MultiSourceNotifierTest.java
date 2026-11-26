package ai.deepright.llm.notifier;

import ai.open.right.workflow.flow.llm.Segment;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.util.HashMap;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

public class MultiSourceNotifierTest {

    @Test
    public void buildSegmentCopiesMetadataWithoutResettingWorkflow() throws Exception {
        Segment original = mock(Segment.class);
        Segment copy = mock(Segment.class);
        when(original.copyWithId()).thenReturn(copy);
        when(original.getMetadata()).thenReturn(new HashMap<>());
        when(original.getContent()).thenReturn("content");
        when(copy.getMetadata()).thenReturn(new HashMap<>());
        when(copy.getWorkflow()).thenReturn("sub");

        Segment result = new MultiSourceNotifier().buildSegment(original, null, null, null);

        Assertions.assertSame(copy, result);
        Assertions.assertEquals("sub", result.getWorkflow());
        verify(original).mark();
    }
}
