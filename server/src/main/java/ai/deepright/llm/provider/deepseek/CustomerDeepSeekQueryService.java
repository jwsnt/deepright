package ai.deepright.llm.provider.deepseek;

import ai.open.right.workflow.flow.llm.LLMQueryService;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.deepseek.DeepSeekQueryService;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStream;
import ai.open.right.workflow.flow.llm.signal.SignalStream;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.BeanUtils;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Slf4j
@Getter
@Setter
public class CustomerDeepSeekQueryService extends DeepSeekQueryService {

    protected Integer webSearch;

    @Override
    public OpenAiStream stream(SignalStream signalStream, OpenAiRequest request) throws Exception {
        return new CustomerDeepSeekStream(ProviderStreamConfig.<OpenAiRequest>builder()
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
                .build().check(), this.webSearch);
    }

    @ConditionalOnProperty(name = "deepseek.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Setter
    @Getter
    public static class CustomerInitConfig extends InitConfig {

        @Value("${deepseek.url.websearch:5000}")
        protected Integer webSearch;

        @Override
        @Bean(name = LLMQueryService.LLM_DEEPSEEK)
        @ConditionalOnMissingBean(name = LLMQueryService.LLM_DEEPSEEK)
        public CustomerDeepSeekQueryService deepSeekQueryService() throws Exception {
            CustomerDeepSeekQueryService deepSeekQueryService = new CustomerDeepSeekQueryService();
            BeanUtils.copyProperties(this, deepSeekQueryService);
            log.info("CustomerDeepSeekQueryService inited");
            return deepSeekQueryService;
        }
    }
}
