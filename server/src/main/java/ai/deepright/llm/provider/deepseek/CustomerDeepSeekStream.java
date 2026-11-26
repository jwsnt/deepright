package ai.deepright.llm.provider.deepseek;

import ai.deepright.feature.FeatureFlag;
import ai.deepright.llm.notifier.MultiSourceFlag;
import ai.deepright.llm.provider.RequestFunCallStore;
import ai.deepright.llm.provider.RequestThinkingUtils;
import ai.open.right.protocol.ProtocolCode;
import ai.open.right.workflow.flow.llm.Segment;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallRequest;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCallResponse;
import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.deepseek.DeepSeekStream;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequestService;
import ai.open.right.workflow.notify.Notifier;
import com.google.common.collect.ImmutableMap;

import java.util.List;
import java.util.Map;

public class CustomerDeepSeekStream extends DeepSeekStream {

    protected Integer webSearch;

    public CustomerDeepSeekStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig, Integer webSearch) throws Exception {
        super(providerRequestConfig);
        this.webSearch = webSearch;
    }

    @Override
    protected void storeFunCallData(ProviderFunCallRequest request, ProviderFunCallResponse response) throws Exception {
        RequestFunCallStore.shouldStoreFunCallData(this.request, request, response, this.historyStore, this.namesService);
    }

    @Override
    // 子类覆盖
    protected void addReason(Map<String, Object> message, Boolean finished) throws Exception {
        super.addReason(message, finished);
        if (finished) {
            RequestThinkingUtils.notifyMessage(this.notifierService, this.request.getMessage(), this.reasoning);
        }
    }
}
