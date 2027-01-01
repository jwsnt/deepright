package ai.open.right.workflow.notify;

import ai.open.right.WorkflowException;
import ai.open.right.protocol.ProtocolCode;
import org.junit.Assert;
import org.junit.Test;

import static org.junit.jupiter.api.Assertions.assertThrows;

public class NothingWriteBackTest {

    @Test
    public void isClosed_defaultFalse() throws Exception {
        NothingWriteBack nwb = new NothingWriteBack();
        Assert.assertFalse(nwb.isClosed());
    }

    @Test
    public void isClosed_afterClose_returnsTrue() throws Exception {
        NothingWriteBack nwb = new NothingWriteBack();
        nwb.close();
        Assert.assertTrue(nwb.isClosed());
    }

    @Test
    public void close_setsClosed() throws Exception {
        NothingWriteBack nwb = new NothingWriteBack();
        Assert.assertFalse(nwb.isClosed());
        nwb.close();
        Assert.assertTrue(nwb.isClosed());
    }

    @Test
    public void checkClosed_whenClosed_throwsSilent915() throws Exception {
        NothingWriteBack nwb = new NothingWriteBack();
        nwb.close();
        WorkflowException exception = assertThrows(WorkflowException.class, nwb::checkClosed);
        Assert.assertEquals(ProtocolCode.C915, exception.getCode());
        Assert.assertTrue(exception.getSilent());
    }

    @Test
    public void nestedWriteBackIsNoOpAndTracksClosedState() throws Exception {
        ai.open.right.workflow.notify.NotifierWriteBack.NothingWriteBack nwb =
                new ai.open.right.workflow.notify.NotifierWriteBack.NothingWriteBack();
        nwb.writeSource(null);
        nwb.writeBack(null);
        nwb.beginFunCallTrack("ignored");
        nwb.beginFunCallTrack();
        nwb.beginChatTrack();
        nwb.closeFunCallTrack();
        Assert.assertNull(nwb.getFunCallTrack());
        Assert.assertFalse(nwb.containFunCallTrack());
        Assert.assertFalse(nwb.containChatTrack());
        Assert.assertFalse(nwb.isClosed());
        nwb.close();
        Assert.assertTrue(nwb.isClosed());
        WorkflowException exception = assertThrows(WorkflowException.class, nwb::checkClosed);
        Assert.assertEquals(ProtocolCode.C915, exception.getCode());
        Assert.assertTrue(exception.getSilent());
        nwb.ignoreClosed();
        nwb.checkClosed();
        Assert.assertTrue(nwb.getIgnoreClosed());
    }
}
