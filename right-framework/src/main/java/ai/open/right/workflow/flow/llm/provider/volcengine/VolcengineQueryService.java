package ai.open.right.workflow.flow.llm.provider.volcengine;

import ai.open.right.workflow.flow.llm.LLMQueryService;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.flow.llm.provider.ProviderRouter;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiQueryService;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStream;
import ai.open.right.workflow.flow.llm.signal.SignalStream;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Setter
@Getter
@Slf4j
public class VolcengineQueryService extends OpenAiQueryService {

    protected VolcengineRequestService volcengineRequestService;

    protected VolcengineRouter volcengineRouter;

    @Override
    public OpenAiStream stream(SignalStream signalStream, OpenAiRequest request) throws Exception {
        // 专用 Stream 保留 FunCall 解析，并让 Volcengine 根据本次请求选择 reasoning 展示行为。
        return new VolcengineStream(ProviderStreamConfig.<OpenAiRequest>builder()
                .providerStorePolicy(this.providerStorePolicy)
                .trackFunCallService(this.trackFunCallService)
                .mediaInlineService(this.mediaInlineService)
                .notifierService(this.notifierService)
                .providerReason(this.providerReason)
                .tokenStatistic(this.tokenStatistic)
                .historyStore(this.historyStore)
                .namesService(this.namesService)
                .signalStream(signalStream)
                .request(request)
                .build().check());
    }

    @Override
    protected ProviderRequestService<OpenAiRequest> request() {
        return this.volcengineRequestService;
    }

    @Override
    protected ProviderRouter<OpenAiRequest> router() {
        return this.volcengineRouter;
    }

    @ConditionalOnProperty(name = "volcengine.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Setter
    @Getter
    public static class InitConfig extends ProviderQueryInitConfig {

        @Autowired
        protected VolcengineRequestService volcengineRequestService;

        @Autowired
        protected VolcengineRouter volcengineRouter;

        @Bean(name = LLMQueryService.LLM_VOLCENGINE)
        @ConditionalOnMissingBean(name = LLMQueryService.LLM_VOLCENGINE)
        public VolcengineQueryService volcengineQueryService() throws Exception {
            VolcengineQueryService volcengineQueryService = new VolcengineQueryService();
            BeanUtils.copyProperties(this, volcengineQueryService);
            log.info("VolcengineQueryService inited.");
            return volcengineQueryService;
        }
    }
}

