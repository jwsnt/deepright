package ai.deepright.workflow.assistant;

import ai.deepright.cli.CliPrinter;
import ai.deepright.feature.FeatureFlag;
import ai.deepright.llm.notifier.MultiSourceFlag;
import ai.deepright.memory.MemoryService;
import ai.deepright.memory.impl.DefMemoryService;
import ai.open.right.WorkflowException;
import ai.open.right.utils.JsonUtils;
import ai.open.right.workflow.flow.WorkflowQueue;
import ai.open.right.workflow.flow.WorkflowTask;
import ai.open.right.workflow.flow.assistant.PassageAssistant;
import ai.open.right.workflow.flow.config.WorkflowConfig;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.notify.Notifier;
import ai.open.right.workflow.sync.SyncConfig;
import ai.open.right.workflow.sync.SyncWorkflowTask;
import com.google.common.collect.ImmutableMap;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.CollectionUtils;
import org.apache.commons.collections.MapUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.util.Collection;
import java.util.List;
import java.util.Map;

@Slf4j
@Getter
@Setter
public class HistoryCloseAssistant extends PassageAssistant {

    protected static final String SCENE = "CHANGE";

    protected static final String EMPTY = "[]";

    protected MemoryService memoryService;

    protected Integer timeout;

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

    // 关闭前提交记忆
    protected void commit(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        this.memoryService.commit(workTask);
    }

    protected void change(WorkflowConfig workflowConfig, WorkflowTask workTask) throws Exception {
        if (!FeatureFlag.isSilent(workTask)) {
            try {
                SyncConfig syncConfig = SyncConfig.builder()
                        // 关闭该任务在LLM将思考内容推送客户端
                        .metadata(ImmutableMap.of(ProviderRequestService.KEY_INTERNAL + "printReason", false))
                        .reQuery(workTask.getQuery())
                        .notifier(Notifier.ENDPOINT)
                        .chat(workTask.getChat())
                        .timeout(this.timeout)
                        .workTask(workTask)
                        .workflow("change")
                        .biz("main")
                        .pure(true)
                        .build();
                Collection<Object> change = this.adjust(JsonUtils.clean(SyncWorkflowTask.exeWorkflow(this.notifierService, syncConfig).get()));
                if (!CollectionUtils.isEmpty(change)) {
                    // 仅存在变更才推送
                    this.notify(workTask, CliPrinter.process(HistoryCloseAssistant.SCENE, MultiSourceFlag.CHANGE), Notifier.SOURCE, JsonUtils.write(change));
                }
            } catch (Exception e) {
                WorkflowException.dolog(e);
            }
        }
    }

    // 用于子类覆盖
    protected Collection<Object> adjust(Collection<Object> change) throws Exception {
        return change;
    }

    protected Collection<Object> adjust(String change) throws Exception {
        List<Object> items = null;
        if (JsonUtils.map(change)) {
            // {
            //  "type" : "json_object",
            //  "items" : [ {
            //      } ]
            // }
            // 如果是对象JSON先尝试获取items数组，如果获取不到或不为数组则迭代查找
            Map<String, Object> data = JsonUtils.read(change, Map.class);
            items = List.class.cast(MapUtils.getObject(data, "items"));
            if (CollectionUtils.isEmpty(items)) {
                for (String key : data.keySet()) {
                    Object val = data.get(key);
                    if (val != null && Collection.class.isAssignableFrom(val.getClass())) {
                        items = List.class.cast(val);
                    }
                }
            }
            // 平铺结构
            // {"type":"json_object","status":0,"name":"xxx.txt","path":".../xxx"}
            if (CollectionUtils.isEmpty(items)) {
                items = List.of(data);
            }
        } else if (JsonUtils.array(change)) {
            // 本身为数组结构
            items = List.class.cast(JsonUtils.read(change, List.class));
        }
        // Json字符串不为空（{}或[]）但没有解析出内容
        WorkflowException.checkCondition(!JsonUtils.empty(change) && CollectionUtils.isEmpty(items), "The file change JSON is invalid: " + change);
        return this.adjust(items);
    }

    @Configuration
    @Setter
    @Getter
    public static class DefaultInitConfig extends InitConfig {

        @Autowired
        @Qualifier(DefMemoryService.NAME)
        protected MemoryService memoryService;

        @Autowired
        protected WorkflowQueue workflowQueue;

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