package ai.deepright.recent;

import ai.deepright.llm.optimize.RequestFunCall;
import ai.open.right.workflow.config.NamesService;
import ai.open.right.workflow.flow.llm.LLMQuery;
import ai.open.right.workflow.flow.llm.config.LLMConfig;
import ai.open.right.workflow.flow.llm.config.LLMFunCall;
import ai.open.right.workflow.flow.llm.provider.ProviderFunCall;
import ai.open.right.workflow.flow.llm.provider.ProviderRequest;
import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.List;

import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

public class RequestFunCallBranchTest {

    @Test
    public void nonFunctionToolBypassesFunctionFiltering() throws Exception {
        NamesService names = mock(NamesService.class);
        RequestFunCall filter = new RequestFunCall();
        filter.setNamesService(names);
        LLMFunCall tool = new LLMFunCall();
        tool.setType("deepseek_web_search");
        tool.setName("web_search");
        ProviderRequest request = new ProviderRequest();
        request.setFunCalls(new ArrayList<>(List.of(tool)));

        filter.allowed(request, new LLMConfig(), mock(LLMQuery.class));

        Assertions.assertEquals(1, request.getFunCalls().size());
    }

    @Test
    public void functionToolStillRunsExistingFilteringChain() throws Exception {
        NamesService names = mock(NamesService.class);
        when(names.decode("tool")).thenReturn(new String[]{"biz", "tool"});
        FilteringRequestFunCall filter = new FilteringRequestFunCall();
        filter.setNamesService(names);
        LLMFunCall tool = new LLMFunCall();
        tool.setName("tool");
        ProviderRequest request = new ProviderRequest();
        request.setFunCalls(new ArrayList<>(List.of(tool)));

        filter.allowed(request, new LLMConfig(), mock(LLMQuery.class));

        Assertions.assertTrue(request.getFunCalls().isEmpty());
    }

    private static class FilteringRequestFunCall extends RequestFunCall {
        @Override
        protected Boolean isProviderSupport(ProviderRequest providerRequest, LLMConfig llmConfig, LLMQuery llmQuery, String funcall) {
            return false;
        }
    }
}
