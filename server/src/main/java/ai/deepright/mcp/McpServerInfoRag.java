package ai.deepright.mcp;

import ai.open.right.WorkflowException;
import ai.open.right.resouce.ResourceService;
import ai.open.right.workflow.config.NamesService;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCall;
import ai.open.right.workflow.flow.llm.rag.RagConfig;
import ai.open.right.workflow.flow.llm.rag.RagData;
import ai.open.right.workflow.flow.llm.rag.RagService;
import ai.open.right.workflow.flow.llm.rag.mcp.RagMcpInstructions;
import jakarta.annotation.PostConstruct;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.CollectionUtils;
import org.apache.commons.io.IOUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.io.BufferedInputStream;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;

@Getter
@Setter
@Slf4j
public class McpServerInfoRag extends RagMcpInstructions {

    protected ResourceService resourceService;

    protected NamesService namesService;

    protected String template4toolsList;

    protected String template4tools;

    @PostConstruct
    public void init() throws Exception {
        this.template4toolsList = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4toolsList).openStream()), StandardCharsets.UTF_8);
        this.template4tools = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4tools).openStream()), StandardCharsets.UTF_8);
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4toolsList), "The template tools list must not be empty");
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4tools), "The template tools must not be empty");
    }

    @Override
    protected String buildInstructions(RagConfig ragConfig, RagData ragData, Map<String, String> instructions) throws Exception {
        Set<String> tools = this.buildToolsList(ragConfig, ragData);
        if (!CollectionUtils.isEmpty(tools)) {
            StringBuffer buffer = new StringBuffer();
            for (String key : instructions.keySet()) {
                // 仅在可用Fun Call列表时添加
                if (tools.contains(key)) {
                    buffer.append(this.template4toolsList.replace("#name", key).replace("#instructions", instructions.get(key))).append(System.lineSeparator());
                }
            }
            return buffer.toString();
        } else {
            return "";
        }
    }

    protected Set<String> buildToolsList(RagConfig ragConfig, RagData ragData) throws Exception {
        return !CollectionUtils.isEmpty(ragData.getRequest().getFunCalls()) ? ragData.getRequest().getFunCalls().stream()
                .map(ProviderFunCall::getName)
                .map(name -> {
                    try {
                        return this.namesService.decode(name)[0];
                    } catch (Exception e) {
                        WorkflowException.dolog(e);
                        return null;
                    }
                })
                .filter(name -> name != null && !name.isBlank())
                .collect(Collectors.toSet()) : null;
    }

    @Override
    protected void update(RagConfig ragConfig, RagData ragData, String content) throws Exception {
        String replace = ragConfig.getReplace();
        if (!StringUtils.isEmpty(replace) && !StringUtils.isEmpty(content)) {
            RagService.updatePrompt(ragConfig, ragData, replace, this.template4tools.replace("#tools_list", content));
        }
    }

    @ConditionalOnProperty(name = "mcp.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Getter
    @Setter
    public static class McpServerInfoInitConfig extends InitConfig {

        @Autowired
        protected ResourceService resourceService;

        @Autowired
        protected NamesService namesService;

        @Value("${mcp.rag.serverInfo.tools_list:classpath:config/main/tools_list.md}")
        protected String template4toolsList;

        @Value("${mcp.rag.serverInfo.tools:classpath:config/main/tools.md}")
        protected String template4tools;

        @Override
        @Bean(RagMcpInstructions.RAG_KEY)
        @ConditionalOnMissingBean(name = RagMcpInstructions.RAG_KEY)
        public RagMcpInstructions ragMcpInstructions() throws Exception {
            McpServerInfoRag mcpServerInfoRag = new McpServerInfoRag();
            BeanUtils.copyProperties(this, mcpServerInfoRag);
            log.info("McpServerInfoRag inited");
            return mcpServerInfoRag;
        }
    }
}
