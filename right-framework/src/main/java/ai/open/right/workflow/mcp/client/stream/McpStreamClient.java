package ai.open.right.workflow.mcp.client.stream;

import ai.open.right.WorkflowException;
import ai.open.right.workflow.mcp.McpMethod;
import ai.open.right.workflow.mcp.client.McpClient;
import ai.open.right.workflow.mcp.client.dimension.McpDimension;
import com.google.common.cache.Cache;
import com.google.common.cache.CacheBuilder;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.http.impl.nio.client.CloseableHttpAsyncClient;

import java.util.List;
import java.util.Map;
import java.util.concurrent.Callable;

@Slf4j
public class McpStreamClient extends McpClient {

    @Getter
    protected final Cache<String, List<Map<String, Object>>> cache = CacheBuilder.newBuilder().maximumSize(Integer.MAX_VALUE).build();

    @Setter
    @Getter
    protected McpStreamHandler handler;

    @Getter
    protected Boolean modern;

    public McpStreamClient(CloseableHttpAsyncClient client, Boolean modern, String name, String http, Map<String, String> headers, Integer timeout) throws Exception {
        super(timeout);
        try {
            this.handler = this.buildHandler(client, this.modern = modern, http, headers);
            super.stdOutput = this.handler;
            super.stdInput = this.handler;
            this.init(name);
        } catch (Exception e) {
            WorkflowException.dolog(e);
            this.close();
            throw e;
        }
    }

    public McpStreamClient(CloseableHttpAsyncClient client, String name, String http, Map<String, String> headers, Integer timeout) throws Exception {
        this(client, Boolean.FALSE, name, http, headers, timeout);
    }

    public List<Map<String, Object>> resourcesTemplatesList(McpDimension dimension) throws Exception {
        return this.cache.get(McpMethod.KEY_RESOURCES_TEMPLATES_LIST, new McpStreamClient.ResourceTemplateListCallable());
    }

    public List<Map<String, Object>> resourcesList(McpDimension dimension) throws Exception {
        return this.cache.get(McpMethod.KEY_RESOURCES_LIST, new McpStreamClient.ResourceListCallable());
    }

    @Override
    public List<Map<String, Object>> promptList(McpDimension dimension) throws Exception {
        return this.cache.get(McpMethod.KEY_PROMPTS_LIST, new McpStreamClient.PromptListCallable());
    }

    @Override
    public List<Map<String, Object>> toolsList(McpDimension dimension) throws Exception {
        return this.cache.get(McpMethod.KEY_TOOLS_LIST, new McpStreamClient.ToolsListCallable());
    }

    protected McpStreamHandler buildHandler(CloseableHttpAsyncClient client, Boolean modern, String http, Map<String, String> headers) {
        return modern ? new McpModernHandler(client, headers, http) : new McpStreamHandler(client, headers, http);
    }

    @Override
    protected Boolean isModern() throws Exception {
        return this.modern;
    }

    protected class ResourceTemplateListCallable implements Callable<List<Map<String, Object>>> {

        @Override
        public List<Map<String, Object>> call() throws Exception {
            // 缓存，不支持McpDimension
            return McpStreamClient.super.resourcesTemplatesList(null);
        }
    }

    protected class ResourceListCallable implements Callable<List<Map<String, Object>>> {

        @Override
        public List<Map<String, Object>> call() throws Exception {
            // 缓存，不支持McpDimension
            return McpStreamClient.super.resourcesList(null);
        }
    }

    protected class PromptListCallable implements Callable<List<Map<String, Object>>> {

        @Override
        public List<Map<String, Object>> call() throws Exception {
            // 缓存，不支持McpDimension
            return McpStreamClient.super.promptList(null);
        }
    }

    protected class ToolsListCallable implements Callable<List<Map<String, Object>>> {

        @Override
        public List<Map<String, Object>> call() throws Exception {
            // 缓存，不支持McpDimension
            return McpStreamClient.super.toolsList(null);
        }
    }
}
