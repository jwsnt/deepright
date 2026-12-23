package ai.open.right.workflow.mcp;

// MCP支持方法
public interface McpMethod {

    public static final String KEY_NOTIFICATIONS_INITIALIZED = "NOTIFICATIONS/INITIALIZED";

    public static final String KEY_RESOURCES_TEMPLATES_LIST = "RESOURCES/TEMPLATES/LIST";

    public static final String KEY_RESOURCES_LIST = "RESOURCES/LIST";

    public static final String KEY_RESOURCES_READ = "RESOURCES/READ";

    public static final String KEY_PROMPTS_LIST = "PROMPTS/LIST";

    public static final String KEY_PROMPTS_GET = "PROMPTS/GET";

    public static final String KEY_TOOLS_CALL = "TOOLS/CALL";

    public static final String KEY_TOOLS_LIST = "TOOLS/LIST";

    public static final String KEY_INITIALIZE = "INITIALIZE";

    // Modern: server/discover
    public static final String KEY_SERVER_DISCOVER = "SERVER/DISCOVER";
}
