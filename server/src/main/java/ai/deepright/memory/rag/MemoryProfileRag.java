package ai.deepright.memory.rag;

import ai.deepright.feature.FeatureFlag;
import ai.open.right.WorkflowException;
import ai.open.right.resouce.ResourceService;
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
import org.apache.commons.io.IOUtils;
import org.apache.commons.lang3.StringUtils;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import java.io.BufferedInputStream;
import java.nio.charset.StandardCharsets;

@Getter
@Setter
@Slf4j
public class MemoryProfileRag extends RagCondition implements RagService {

    public static final String RAG_KEY = "rag_profile";

    protected ResourceService resourceService;

    protected String template4user;

    protected String template4soul;

    @PostConstruct
    public void init() throws Exception {
        this.template4soul = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4soul).openStream()), StandardCharsets.UTF_8);
        this.template4user = IOUtils.toString(new BufferedInputStream(this.resourceService.url(this.template4user).openStream()), StandardCharsets.UTF_8);
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4soul), "The template soul must not be empty");
        WorkflowException.checkCondition(StringUtils.isEmpty(this.template4user), "The template user must not be empty");
    }

    @Override
    public RagFuture rag(RagConfig ragConfig, RagData ragData) throws Exception {
        if (!this.allowed(ragConfig, ragData)) {
            return RagFuture.NOTHING;
        }
        this.updateUser(ragConfig, ragData);
        this.updateSoul(ragConfig, ragData);
        return new RagAtOnce(ragConfig);
    }

    protected void updateUser(RagConfig ragConfig, RagData ragData) throws Exception {
        // 仅需更新User
        if (FeatureFlag.isDisabledSoul(ragData.getQuery()) && !FeatureFlag.isDisableUser(ragData.getQuery())) {
            ragData.setPrompt(this.template4user);
        }
    }

    protected void updateSoul(RagConfig ragConfig, RagData ragData) throws Exception {
        // 仅需更新Soul
        if (FeatureFlag.isDisableUser(ragData.getQuery()) && !FeatureFlag.isDisabledSoul(ragData.getQuery())) {
            ragData.setPrompt(this.template4soul);
        }
    }

    @Configuration
    @Setter
    @Getter
    public static class InitConfig extends ConditionInitConfig {

        @Autowired
        protected ResourceService resourceService;

        @Value("${memory.profile.template.refresh_user:classpath:config/memory/refresh_user.md}")
        protected String template4user;

        @Value("${memory.profile.template.refresh_soul:classpath:config/memory/refresh_soul.md}")
        protected String template4soul;

        @Bean(MemoryProfileRag.RAG_KEY)
        @ConditionalOnMissingBean(name = MemoryProfileRag.RAG_KEY)
        public MemoryProfileRag memoryProfileRag() throws Exception {
            MemoryProfileRag memoryProfileRag = new MemoryProfileRag();
            BeanUtils.copyProperties(this, memoryProfileRag);
            log.info("MemoryProfileRag inited, timeout4Condition={}", memoryProfileRag.getTimeout4Condition());
            return memoryProfileRag;
        }
    }
}
