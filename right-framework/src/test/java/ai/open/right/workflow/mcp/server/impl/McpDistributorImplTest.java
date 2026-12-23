package ai.open.right.workflow.mcp.server.impl;

import ai.open.right.workflow.mcp.server.McpCmdExportService;
import ai.open.right.workflow.mcp.server.McpRequest;
import org.easymock.EasyMock;
import org.junit.Test;
import org.easymock.Capture;
import org.easymock.CaptureType;
import java.util.Collections;

public class McpDistributorImplTest {
    @Test
    public void testDistribute() throws Exception {
        McpDistributorImpl distributor = new McpDistributorImpl();
        McpCmdExportService service = EasyMock.createMock(McpCmdExportService.class);
        distributor.setCmdServices(Collections.singletonMap("method", service));
        
        McpRequest request = EasyMock.createMock(McpRequest.class);
        EasyMock.expect(request.getMethod()).andReturn("method").anyTimes();
        EasyMock.expect(request.getId()).andReturn("123").anyTimes();
        service.cmd(request);
        EasyMock.expectLastCall().once();
        
        EasyMock.replay(service, request);
        distributor.distribute(request);
        EasyMock.verify(service, request);
    }

    @Test
    public void testDistributeUnsupported() throws Exception {
        McpDistributorImpl distributor = new McpDistributorImpl();
        distributor.setCmdServices(Collections.emptyMap());
        McpRequest request = EasyMock.createMock(McpRequest.class);
        EasyMock.expect(request.getMethod()).andReturn("unsupported").anyTimes();
        EasyMock.expect(request.getId()).andReturn("1").anyTimes();
        request.error(EasyMock.anyString());
        EasyMock.expectLastCall().once();
        
        EasyMock.replay(request);
        distributor.distribute(request);
        EasyMock.verify(request);
    }

    @Test
    public void testDistributeUnsupportedWithoutIdDoesNotAddSlashToError() throws Exception {
        McpDistributorImpl distributor = new McpDistributorImpl();
        distributor.setCmdServices(Collections.emptyMap());
        McpRequest request = EasyMock.createMock(McpRequest.class);
        EasyMock.expect(request.getMethod()).andReturn("unsupported").anyTimes();
        EasyMock.expect(request.getId()).andReturn(null).anyTimes();
        Capture<String> message = EasyMock.newCapture(CaptureType.FIRST);
        request.error(EasyMock.capture(message));
        EasyMock.expectLastCall().once();

        EasyMock.replay(request);
        distributor.distribute(request);
        EasyMock.verify(request);
        org.junit.Assert.assertEquals("Can not support method: unsupported", message.getValue());
    }
}
