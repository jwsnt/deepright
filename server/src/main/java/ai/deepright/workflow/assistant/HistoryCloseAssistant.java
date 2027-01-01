package ai.deepright.workflow.assistant;

import ai.deepright.cli.CliPrinter;
import ai.deepright.feature.FeatureField;
import ai.deepright.feature.FeatureFlag;
import ai.deepright.llm.notifier.MultiSourceFlag;
import ai.deepright.memory.MemoryService;
import ai.deepright.memory.impl.DefMemoryService;
import ai.deepright.utils.TemplateChecker;
import ai.open.right.WorkflowException;
import ai.open.right.resouce.ResourceService;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.WorkflowQueue;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.assistant.PassageAssistant;
import ai.open.right.workflow.flow.config.WorkflowConfig;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.notify.Notifier;
import ai.open.right.workflow.sync.SyncConfig;
import ai.open.right.workflow.sync.SyncWorkflowTask;
import jakarta.annotation.PostConstruct;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.CollectionUtils;
import org.apache.commons.io.IOUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.io.BufferedInputStream;
import java.io.StringReader;
import java.nio.charset.StandardCharsets;
import java.util.*;

@Slf4j
@Getter
@Setter
public class HistoryCloseAssistant extends PassageAssistant {

    protected static final String SCENE = "CHANGE";

    protected ResourceService resourceService;

    protected MemoryService memoryService;

    protected String template4change;

    protected Integer timeout;

    @PostConstruct
    public void init() throws Exception {
        this.template4change = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4change).openStream()), StandardCharsets.UTF_8);
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4change), "The template change must not be empty");
    }

    @Override
    public void execute(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        // 测试请求只用于连通性探测，绝不能提交或更新记忆。
        if (!FeatureFlag.isTest(workTask)) {
            // Cron、Task、Daemon、普通会话所有场景均触发commit
            this.commit(workflowConfig, workTask);
        }
        if (FeatureFlag.isDaemon(workTask)) {
            // 后台任务标记不关闭通道，@See CliTaskFunction && KnowledgeService
            this.chainOr2Endpoint(workflowConfig, workTask, workTask.getQuery());
        } else {
            this.change(workflowConfig, workTask);
            super.execute(workflowConfig, workTask.emptyQuery());
        }
    }

    protected Map<String, Object> metadata(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        Map<String, Object> metadata = new HashMap<>(workTask.getMetadata());
        // 关闭历史总结允许模型无变更时返回空正文；该标记只作用于本次内部请求，不改变全局默认校验。
        metadata.put(ProviderRequestService.KEY_INTERNAL + "allowedEmpty", true);
        metadata.put(ProviderRequestService.KEY_INTERNAL + "printReason", false);
        metadata.remove(FeatureField.KEY_SITE);
        return metadata;
    }

    // 关闭前提交记忆
    protected void commit(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        this.memoryService.commit(workTask);
    }

    protected String query(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        String change = this.template4change.replace("#query", workTask.getOriginal());
        change = change.replace("#answer", workTask.getQuery());
        if (log.isWarnEnabled() && !TemplateChecker.check(change)) {
            log.warn("The error template contains unexpected characters, please check: {}", change);
        }
        return change;
    }

    protected void change(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        // 非静默且存在文件变更
        if (!FeatureFlag.isSilent(workTask) && FeatureFlag.isChanged(workTask)) {
            try {
                SyncConfig syncConfig = SyncConfig.builder()
                        .chat(workTask.getChat()).timeout(this.timeout)
                        // 关闭该任务在LLM将思考内容推送客户端
                        .metadata(this.metadata(workflowConfig, workTask))
                        .reQuery(this.query(workflowConfig, workTask))
                        .notifier(Notifier.ENDPOINT)
                        .workTask(workTask)
                        .workflow("change")
                        .biz("main")
                        .pure(true)
                        .build();
                Collection<String> change = this.adjust(workflowConfig, workTask, JsonUtils.clean(SyncWorkflowTask.exeWorkflow(this.notifierService, syncConfig).get()));
                if (!CollectionUtils.isEmpty(change)) {
                    // 仅存在变更才推送
                    this.notify(workTask, CliPrinter.process(HistoryCloseAssistant.SCENE, MultiSourceFlag.CHANGE), Notifier.SOURCE, JsonUtils.write(change));
                }
            } catch (Exception e) {
                WorkflowException.dolog(e);
            }
        }
    }

    protected Collection<String> adjust(WorkflowConfig workflowConfig, WorkflowTask workTask, String change) throws Exception {
        // 返回JSON不稳定，改为纯文本解析
        String json = JsonUtils.clean(change);
        List<String> items = null;
        if (JsonUtils.array(json)) {
            // 错误兼容
            items = JsonUtils.read(json, List.class);
        } else {
            // 使用原始内容
            items = IOUtils.readLines(new StringReader(change));
        }
        items = items.stream()
                .filter(Objects::nonNull)
                .map(String::trim)
                .filter(s -> !s.isEmpty())
                .toList();
        return this.adjust(workflowConfig, workTask, items);
    }

    // 用于子类覆盖
    protected Collection<String> adjust(WorkflowConfig workflowConfig, WorkflowTask workTask, Collection<String> change) throws Exception {
        return change;
    }

    @Configuration
    @Setter
    @Getter
    public static class DefaultInitConfig extends InitConfig {

        @Autowired
        protected ResourceService resourceService;

        @Autowired
        @Qualifier(DefMemoryService.NAME)
        protected MemoryService memoryService;

        @Autowired
        protected WorkflowQueue workflowQueue;

        @Value("${history.close.change:classpath:config/main/change_query.md}")
        protected String template4change;

        @Value("${history.close.timeout:300000}")
        protected Integer timeout;

        @Override
        @Bean(PassageAssistant.WORKFLOW_NAME)
        @ConditionalOnMissingBean(name = PassageAssistant.WORKFLOW_NAME)
        public HistoryCloseAssistant passageAssistant() throws Exception {
            HistoryCloseAssistant historyCloseAssistant = new HistoryCloseAssistant();
            BeanUtils.copyProperties(this, historyCloseAssistant);
            log.info("HistoryCloseAssistant inited");
            return historyCloseAssistant;
        }
    }
}
