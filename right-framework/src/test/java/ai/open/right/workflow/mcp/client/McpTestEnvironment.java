package ai.open.right.workflow.mcp.client;

import org.springframework.util.StringUtils;

import java.io.IOException;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;

public final class McpTestEnvironment {

    private static final Map<String, Boolean> FAST_MCP_AVAILABILITY = new ConcurrentHashMap<>();

    private McpTestEnvironment() {
    }

    public static boolean hasFastMcp(String pythonExecutable) {
        if (!StringUtils.hasText(pythonExecutable)) {
            return false;
        }
        return FAST_MCP_AVAILABILITY.computeIfAbsent(pythonExecutable, McpTestEnvironment::probeFastMcp);
    }

    private static boolean probeFastMcp(String pythonExecutable) {
        try {
            Process process = new ProcessBuilder(pythonExecutable, "-c", "from fastmcp import FastMCP")
                    .redirectErrorStream(true)
                    .redirectOutput(ProcessBuilder.Redirect.DISCARD)
                    .start();
            if (!process.waitFor(5, TimeUnit.SECONDS)) {
                process.destroyForcibly();
                return false;
            }
            return process.exitValue() == 0;
        } catch (IOException e) {
            return false;
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return false;
        }
    }
}
