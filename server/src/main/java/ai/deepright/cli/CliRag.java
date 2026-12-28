package ai.deepright.cli;

import ai.deepright.feature.FeatureField;
import ai.deepright.feature.FeatureFlag;
import ai.deepright.feature.FeatureUtils;
import ai.deepright.router.RouterAgent;
import ai.deepright.skills.SkillsChecker;
import ai.deepright.utils.SecurityTruncater;
import ai.open.right.WorkflowException;
import ai.open.right.resouce.ResourceService;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.flow.llm.rag.RagCondition;
import ai.open.right.workflow.flow.llm.rag.RagConfig;
import ai.open.right.workflow.flow.llm.rag.RagData;
import ai.open.right.workflow.flow.llm.rag.RagService;
import ai.open.right.workflow.flow.llm.rag.future.RagAtOnce;
import ai.open.right.workflow.flow.llm.rag.future.RagFuture;
import jakarta.annotation.PostConstruct;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.io.IOUtils;
import org.apache.commons.lang3.ArrayUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.io.BufferedInputStream;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;

@Getter
@Setter
@Slf4j
public class CliRag extends RagCondition implements RagService {

    public static final String KEY_FILE_SYSTEM = "file_system";

    public static final String KEY_DEVICE = "device";

    public static final String KEY_CHAT = "chat";

    public static final String RAG_KEY = "rag_env";

    protected ResourceService resourceService;

    protected SkillsChecker skillsChecker;

    protected String template4workspace;

    protected String template4sandbox;

    protected String template4mainWsl;

    protected String template4mcpList;

    protected String template4email;

    protected String template4mcp;

    protected Integer truncate4soul;

    protected Integer truncate4user;

    protected Integer truncate4mcp;

    @PostConstruct
    public void init() throws Exception {
        this.template4workspace = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4workspace).openStream()), StandardCharsets.UTF_8);
        this.template4sandbox = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4sandbox).openStream()), StandardCharsets.UTF_8);
        this.template4mainWsl = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4mainWsl).openStream()), StandardCharsets.UTF_8);
        this.template4mcpList = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4mcpList).openStream()), StandardCharsets.UTF_8);
        this.template4email = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4email).openStream()), StandardCharsets.UTF_8);
        this.template4mcp = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4mcp).openStream()), StandardCharsets.UTF_8);
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4workspace), "The template workspace must not be empty");
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4mcpList), "The template mcp list must not be empty");
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4sandbox), "The template sandbox must not be empty");
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4email), "The template email must not be empty");
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4mcp), "The template mcp must not be empty");
    }

    @Override
    public RagFuture rag(RagConfig ragConfig, RagData ragData) throws Exception {
        if (!this.allowed(ragConfig, ragData)) {
            return RagFuture.NOTHING;
        }
        // 从CLi更新上报
        this.fetchAgentFromId(ragConfig, ragData);
        this.updateFileSystem(ragConfig, ragData);
        this.updateWorkspace(ragConfig, ragData);
        // MCP需要在APP之前
        this.updateMcpConfig(ragConfig, ragData);
        // 只读更新
        this.updateReadonly(ragConfig, ragData);
        this.updateTerminal(ragConfig, ragData);
        this.updateProvider(ragConfig, ragData);
        this.updateSandbox(ragConfig, ragData);
        this.updateExtract(ragConfig, ragData);
        this.updateConfig(ragConfig, ragData);
        this.updateOrigin(ragConfig, ragData);
        this.updateDevice(ragConfig, ragData);
        this.updateAgent(ragConfig, ragData);
        this.updateEmail(ragConfig, ragData);
        this.updateChat(ragConfig, ragData);
        this.updateSoul(ragConfig, ragData);
        this.updateUser(ragConfig, ragData);
        this.updateSys(ragConfig, ragData);
        this.updateApp(ragConfig, ragData);
        this.updateDir(ragConfig, ragData);
        this.updateWsl(ragConfig, ragData);
        return new RagAtOnce(ragConfig);
    }

    @Override
    protected Boolean allowed(RagConfig ragConfig, RagData ragData) throws Exception {
        // 跳过测试请求
        return super.allowed(ragConfig, ragData) && !FeatureFlag.isTest(ragData.getQuery());
    }

    protected void fetchAgentFromId(RagConfig ragConfig, RagData ragData) throws Exception {
        // 获取当前Agent信息
        RouterAgent agent = this.buildAgent(ragData.getQuery());
        if (agent != null) {
            // 未传agentId（如Task任务或后台任务）则跳过
            // 对齐 FeatureFlag和FeatureUtils
            ragData.getQuery().putMetadata(FeatureField.KEY_KNOWLEDGE_CONTENT, agent.getKnowledge());
            ragData.getQuery().putMetadata(FeatureField.KEY_WORKSPACE, agent.getWorkspace());
            ragData.getQuery().putMetadata(FeatureField.KEY_SKILLS, agent.getSkills());
            ragData.getQuery().putMetadata(FeatureField.KEY_MEDIA, agent.getMedia());
            ragData.getQuery().putMetadata(FeatureField.KEY_SOUL, agent.getSoul());
            ragData.getQuery().putMetadata(FeatureField.KEY_USER, agent.getUser());
        }
    }

    protected void updateFileSystem(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), CliRag.KEY_FILE_SYSTEM);
        if (!StringUtils.isEmpty(replace)) {
            String fileSystem = (FeatureFlag.isSandbox(ragData.getQuery()) ? this.template4sandbox : this.template4workspace);
            if (StringUtils.isEmpty(fileSystem)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli file system can not be empty");
                }
                fileSystem = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, fileSystem);
        }
    }

    protected void updateWorkspace(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_WORKSPACE);
        if (!StringUtils.isEmpty(replace)) {
            String workspace = FeatureUtils.buildWorkspace(ragData.getQuery());
            if (StringUtils.isEmpty(workspace)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli workspace can not be empty");
                }
                workspace = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, workspace);
        }
    }

    protected void updateMcpConfig(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_MCP);
        if (!StringUtils.isEmpty(replace)) {
            String mcpList = FeatureUtils.buildMcpList(ragData.getQuery());
            String template4mcp = this.template4mcp.replace("#mcp_path", FeatureUtils.buildMcpPath(ragData.getQuery()));
            StringBuffer servers = new StringBuffer();
            if (!StringUtils.isEmpty(mcpList)) {
                for (Map<String, Object> each : (List<Map<String, Object>>) (JsonUtils.read(mcpList, List.class))) {
                    String desc = MapUtils.getString(each, "description");
                    String name = MapUtils.getString(each, "name");
                    if (!StringUtils.isEmpty(name) && !StringUtils.isEmpty(desc)) {
                        servers.append(this.template4mcpList.replace("#name", name).replace("#description", SecurityTruncater.truncate(desc, this.truncate4mcp))).append(System.lineSeparator());
                    } else if (log.isDebugEnabled()) {
                        log.debug("Mcp server is error:{}-{}", name, desc);
                    }
                }
            }
            template4mcp = template4mcp.replace("#mcp_list", servers);
            RagService.updatePrompt(ragConfig, ragData, replace, template4mcp);
        }
    }

    protected void updateSandbox(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_SANDBOX_PATH);
        if (!StringUtils.isEmpty(replace) && FeatureFlag.isSandbox(ragData.getQuery())) {
            String sandboxPath = FeatureUtils.buildSandBoxPath(ragData.getQuery());
            if (StringUtils.isEmpty(sandboxPath)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli sandbox path can not be empty");
                }
                sandboxPath = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, sandboxPath);
        }
    }

    protected void updateReadonly(RagConfig ragConfig, RagData ragData) throws Exception {
        if (FeatureFlag.isReadonly(ragData.getQuery())) {
            ragData.getQuery().putMetadata(ProviderRequestService.KEY_INTERNAL + "writeable", false);
        }
    }

    protected void updateTerminal(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_TERMINAL);
        if (!StringUtils.isEmpty(replace)) {
            String terminal = FeatureUtils.buildTerminal(ragData.getQuery());
            if (StringUtils.isEmpty(terminal)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli terminal can not be empty");
                }
                terminal = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, terminal);
        }
    }

    protected void updateProvider(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), ProviderRequestService.KEY_PROVIDER.replaceFirst(ProviderRequestService.KEY_INTERNAL, ""));
        if (!StringUtils.isEmpty(replace)) {
            String provider = FeatureUtils.buildTargetProvider(ragData.getQuery());
            if (StringUtils.isEmpty(provider)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli provider can not be empty");
                }
                provider = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, provider);
        }
    }

    protected void updateExtract(RagConfig ragConfig, RagData ragData) throws Exception {
        if (ragData.getQuery().isEntry() && FeatureFlag.isSkillExtract(ragData.getQuery())) {
            // Extract（SOUL/USER/Knowledge提炼）任务关闭上下文
            ragData.getQuery().putMetadata("__containHistories", false);
        }
    }

    protected void updateConfig(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_CONFIG);
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, FeatureUtils.buildConfig(ragData.getQuery()));
        }
    }

    protected void updateOrigin(RagConfig ragConfig, RagData ragData) throws Exception {
        // 上游标准报文头，首字母大写
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_ORIGIN.toLowerCase());
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, FeatureUtils.buildOrigin(ragData.getQuery()));
        }
    }


    protected void updateDevice(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), CliRag.KEY_DEVICE);
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, ragData.getQuery().getDevice());
        }
    }

    protected void updateAgent(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_AGENTID);
        if (!StringUtils.isEmpty(replace)) {
            String agent = FeatureUtils.buildAgentId(ragData.getQuery());
            if (StringUtils.isEmpty(agent)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli agent can not be empty");
                }
                agent = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, agent);
        }
    }

    protected void updateEmail(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_EMAIL);
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, this.skillsChecker.allowedSkill(ragData.getQuery(), SkillsChecker.PLUGIN_EMAIL_SKILL) ? this.template4email : "");
        }
    }

    protected void updateChat(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), CliRag.KEY_CHAT);
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, ragData.getQuery().getChat());
        }
    }

    // SOUL.md
    protected void updateSoul(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_SOUL);
        if (!StringUtils.isEmpty(replace)) {
            // 可能为空
            String soul = SecurityTruncater.truncate(FeatureUtils.buildSoul(ragData.getQuery()), this.truncate4soul);
            RagService.updatePrompt(ragConfig, ragData, replace, soul);
        }
    }

    // USER.md
    protected void updateUser(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_USER);
        if (!StringUtils.isEmpty(replace)) {
            // 可能为空
            String user = SecurityTruncater.truncate(FeatureUtils.buildUser(ragData.getQuery()), this.truncate4user);
            RagService.updatePrompt(ragConfig, ragData, replace, user);
        }
    }

    protected void updateSys(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_SYS);
        if (!StringUtils.isEmpty(replace)) {
            // 系统类型
            String sys = FeatureUtils.buildSys(ragData.getQuery());
            if (StringUtils.isEmpty(sys)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli sys can not be empty");
                }
                sys = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, sys);
        }
    }

    protected void updateWsl(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_WSL);
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, FeatureFlag.isWsl(ragData.getQuery()) ? this.template4mainWsl : "");
        }
    }

    protected void updateDir(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_DIR);
        if (!StringUtils.isEmpty(replace)) {
            RagService.updatePrompt(ragConfig, ragData, replace, FeatureUtils.buildDir(ragData.getQuery()));
        }
    }

    protected void updateApp(RagConfig ragConfig, RagData ragData) throws Exception {
        String replace = MapUtils.getString(ragConfig.getGlobalConfig(), FeatureField.KEY_APP);
        if (!StringUtils.isEmpty(replace)) {
            String app = FeatureUtils.buildApp(ragData.getQuery());
            if (StringUtils.isEmpty(app)) {
                if (log.isInfoEnabled()) {
                    log.info("The cli app can not be empty");
                }
                app = "";
            }
            RagService.updatePrompt(ragConfig, ragData, replace, app);
        }
    }

    public RouterAgent buildAgent(WorkflowTask workTask) throws Exception {
        RouterAgent[] agents = FeatureUtils.buildRouterAgents(workTask);
        String agentId = FeatureUtils.buildAgentId(workTask);
        // 未传agentId（如Task任务或后台任务）则跳过
        if (!StringUtils.isEmpty(agentId) && !ArrayUtils.isEmpty(agents)) {
            for (RouterAgent each : agents) {
                // 对比ID
                if (StringUtils.equalsIgnoreCase(agentId, each.getAgent())) {
                    return each;
                }
            }
        }
        return null;
    }

    @Configuration
    @Setter
    @Getter
    public static class InitConfig extends ConditionInitConfig {

        @Autowired
        protected ResourceService resourceService;

        @Autowired
        protected SkillsChecker skillsChecker;

        @Value("${cli.rag.template.workspace:classpath:config/main/workspace_def.md}")
        protected String template4workspace;

        @Value("${cli.rag.template.sandbox:classpath:config/main/workspace_sandbox.md}")
        protected String template4sandbox;

        @Value("${cli.rag.template.mainWsl:classpath:config/main/main_wsl.md}")
        protected String template4mainWsl;

        @Value("${cli.rag.template.mcpList:classpath:config/main/mcp_list.md}")
        protected String template4mcpList;

        @Value("${cli.rag.template.email:classpath:config/main/email.md}")
        protected String template4email;

        @Value("${cli.rag.template.mcp:classpath:config/main/mcp.md}")
        protected String template4mcp;

        @Value("${cli.truncate.soul:5120}")
        protected Integer truncate4soul;

        @Value("${cli.truncate.user:5120}")
        protected Integer truncate4user;

        @Value("${cli.truncate.mcp:256}")
        protected Integer truncate4mcp;

        @Bean(CliRag.RAG_KEY)
        @ConditionalOnMissingBean(name = CliRag.RAG_KEY)
        public CliRag cliRag() throws Exception {
            CliRag cliRag = new CliRag();
            BeanUtils.copyProperties(this, cliRag);
            log.info("CliRag inited, timeout4Condition={}", cliRag.getTimeout4Condition());
            return cliRag;
        }
    }
}
