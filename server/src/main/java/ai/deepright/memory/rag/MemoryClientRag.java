package ai.deepright.memory.rag;

import ai.open.right.workflow.flow.llm.rag.RagCondition;
import ai.open.right.workflow.flow.llm.rag.RagConfig;
import ai.open.right.workflow.flow.llm.rag.RagData;
import ai.open.right.workflow.flow.llm.rag.RagService;
import ai.open.right.workflow.flow.llm.rag.future.RagAtOnce;
import ai.open.right.workflow.flow.llm.rag.future.RagFuture;
import ai.open.right.workflow.flow.llm.store.history.History;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.collections.CollectionUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.util.ArrayList;
import java.util.List;
import java.util.Objects;

@Slf4j
public class MemoryClientRag extends RagCondition implements RagService {

    public static final String RAG_KEY = "rag_client";

    @Override
    public RagFuture rag(RagConfig ragConfig, RagData ragData) throws Exception {
        if (!this.allowed(ragConfig, ragData)) {
            return RagFuture.NOTHING;
        }
        this.updateMemory(ragConfig, ragData);
        return new RagAtOnce(ragConfig);
    }

    protected void updateMemory(RagConfig ragConfig, RagData ragData) throws Exception {
        // 开启了客户端降级和客户端会话
        if (ragConfig.getLlmConfig().getClientDowngrade() && ragConfig.getLlmConfig().getClientHistories()) {
            if (!ragData.getQuery().isEntry()) {
                this.retrieve(ragConfig, ragData);
            } else {
                this.store(ragConfig, ragData);
            }
        }
    }

    protected void retrieve(RagConfig ragConfig, RagData ragData) throws Exception {
        List<History> histories = new ArrayList<History>(ragData.getRequest().getMessage().getHistories());
        List<History> retrieve = ragData.getQuery().getMetadata(MemoryClientRag.RAG_KEY, List.class);
        // 可召回，且当前服务端没有任何可用历史上下文（客户端记忆仅做无上下文时的兜底补充）
        if (!CollectionUtils.isEmpty(retrieve) && CollectionUtils.isEmpty(histories)) {
            ragData.getRequest().getMessage().replaceHistories(new  ArrayList<History>(retrieve));
        } else {
            // 删除，释放内存
            ragData.getQuery().delMetadata(MemoryClientRag.RAG_KEY);
        }
    }

    protected void store(RagConfig ragConfig, RagData ragData) throws Exception {
        // 首次为复制客户端消息
        List<History> histories = new ArrayList<History>(ragData.getQuery().getHistories());
        if (!CollectionUtils.isEmpty(histories)) {
            histories.removeIf(item -> !Objects.equals(item.getReference(), History.REFERENCE_CLIENT));
        }
        ragData.getQuery().putMetadata(MemoryClientRag.RAG_KEY, histories);
    }

    @Configuration
    @Setter
    @Getter
    public static class InitConfig extends ConditionInitConfig {

        @Bean(MemoryClientRag.RAG_KEY)
        @ConditionalOnMissingBean(name = MemoryClientRag.RAG_KEY)
        public MemoryClientRag memoryClientRag() throws Exception {
            MemoryClientRag memoryClientRag = new MemoryClientRag();
            BeanUtils.copyProperties(this, memoryClientRag);
            log.info("MemoryClientRag inited, timeout4Condition={}", memoryClientRag.getTimeout4Condition());
            return memoryClientRag;
        }
    }
}
