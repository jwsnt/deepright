package ai.open.right.workflow.flow.llm.provider.bigmodel;

import ai.open.right.workflow.flow.llm.provider.ProviderStreamConfig;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiRequest;
import ai.open.right.workflow.flow.llm.provider.openai.OpenAiStreamFunCall;

/** OpenAI 兼容的 BigModel FunCall Stream；该 provider 可按请求设置是否展示 reasoning。 */
public class BigModelStream extends OpenAiStreamFunCall {

    public BigModelStream(ProviderStreamConfig<OpenAiRequest> providerRequestConfig) throws Exception {
        super(providerRequestConfig);
    }

    @Override
    // 让基类仅在此 provider 显式允许时渲染 reasoning，且不会将其计作正文响应。
    protected Boolean shouldPrintReason() throws Exception {
        return this.request.getPrintReason();
    }
}
