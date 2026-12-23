package ai.open.right.workflow.mcp.server.cmd;

import ai.open.right.workflow.mcp.client.McpModern;
import ai.open.right.workflow.mcp.McpMethod;
import ai.open.right.workflow.mcp.server.McpRequest;
import ai.open.right.workflow.mcp.server.McpResponse;
import ai.open.right.workflow.flow.config.McpExportConfig;
import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.slf4j.LoggerFactory;

import java.util.List;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.*;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.verify;
import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;

class McpCmdDiscoverTest {

    @Test
    void initializesAndWritesDiscoveryCapabilities() throws Exception {
        McpCmdDiscover command = new McpCmdDiscover();
        command.setProject("sample-server");
        command.init();

        McpRequest request = mock(McpRequest.class);
        command.cmd(request);

        ArgumentCaptor<McpResponse> responseCaptor = ArgumentCaptor.forClass(McpResponse.class);
        verify(request).write(responseCaptor.capture());
        McpCmdResponse response = McpCmdResponse.class.cast(responseCaptor.getValue());
        Map<String, Object> result = response.getResult();
        Map<String, Object> meta = Map.class.cast(result.get("_meta"));
        Map<String, Object> serverInfo = Map.class.cast(meta.get("io.modelcontextprotocol/serverInfo"));
        assertEquals("sample-server", serverInfo.get("name"));
        assertEquals("1.0.0", serverInfo.get("version"));
        assertEquals("private", result.get("cacheScope"));
        assertEquals("complete", result.get("resultType"));
        assertEquals(List.of(McpModern.VERSION), result.get("supportedVersions"));
        assertEquals("SERVER/DISCOVER", McpMethod.KEY_SERVER_DISCOVER);
        assertEquals(false, response.getNotifier());
        assertEquals(true, response.getWrap());
        Map<String, Object> capabilities = Map.class.cast(result.get("capabilities"));
        assertEquals(Map.of("listChanged", true), capabilities.get("prompts"));
        assertEquals(Map.of("listChanged", true), capabilities.get("tools"));
        assertEquals(Map.of("listChanged", true, "subscribe", false), capabilities.get("resources"));
    }

    @Test
    void exportIsAValidNoOp() {
        McpCmdDiscover command = new McpCmdDiscover();
        assertDoesNotThrow(() -> command.export(new McpExportConfig()));
    }

    @Test
    void initConfigCopiesProjectAndCoversDebugLoggingBranches() throws Exception {
        McpCmdDiscover.InitConfig initConfig = new McpCmdDiscover.InitConfig();
        initConfig.setProject("application-name");
        Logger logger = (Logger) LoggerFactory.getLogger(McpCmdDiscover.class);
        Level originalLevel = logger.getLevel();
        try {
            logger.setLevel(Level.INFO);
            McpCmdDiscover infoBean = initConfig.mcpCmdDiscover();
            assertEquals("application-name", infoBean.getProject());

            logger.setLevel(Level.DEBUG);
            McpCmdDiscover debugBean = initConfig.mcpCmdDiscover();
            assertEquals("application-name", debugBean.getProject());
        } finally {
            logger.setLevel(originalLevel);
        }
    }
}
