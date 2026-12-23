package ai.deepright.cli;

import ai.deepright.feature.FeatureField;
import ai.open.right.workflow.flow.llm.LLMQuery;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import ai.open.right.workflow.flow.llm.rag.RagConfig;
import ai.open.right.workflow.flow.llm.rag.RagData;
import org.junit.jupiter.api.Test;

import java.util.HashMap;
import java.util.Map;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class CliRagFallbackTest {

    private static RagData data(Map<String, Object> metadata, String prompt) {
        LLMQuery query = mock(LLMQuery.class);
        when(query.getMetadata()).thenReturn(metadata);
        return RagData.builder().query(query).prompt(prompt).build();
    }

    private static RagConfig config(Map<String, Object> replacements) {
        RagConfig config = new RagConfig();
        config.setGlobalConfig(replacements);
        return config;
    }

    @Test
    void missingOptionalCliValuesReplaceTheirTokensWithEmptyStrings() throws Exception {
        CliRag rag = new CliRag();
        rag.setTemplate4workspace("");
        Map<String, Object> replacements = new HashMap<>();
        replacements.put(CliRag.KEY_FILE_SYSTEM, "<fs>");
        replacements.put(FeatureField.KEY_WORKSPACE, "<workspace>");
        replacements.put(FeatureField.KEY_TERMINAL, "<terminal>");
        replacements.put(ProviderRequestService.KEY_PROVIDER.replaceFirst(ProviderRequestService.KEY_INTERNAL, ""), "<provider>");
        replacements.put(FeatureField.KEY_AGENTID, "<agent>");
        replacements.put(FeatureField.KEY_SYS, "<sys>");
        replacements.put(FeatureField.KEY_APP, "<app>");
        String prompt = "<fs>|<workspace>|<terminal>|<provider>|<agent>|<sys>|<app>";
        RagData data = data(new HashMap<>(), prompt);

        rag.updateFileSystem(config(replacements), data);
        rag.updateWorkspace(config(replacements), data);
        rag.updateTerminal(config(replacements), data);
        rag.updateProvider(config(replacements), data);
        rag.updateAgent(config(replacements), data);
        rag.updateSys(config(replacements), data);
        rag.updateApp(config(replacements), data);

        assertEquals("|||||darwin|", data.getPrompt());
    }

    @Test
    void suppliedValuesAndSandboxFilesystemAreUsed() throws Exception {
        CliRag rag = new CliRag();
        rag.setTemplate4workspace("workspace-template");
        rag.setTemplate4sandbox("sandbox-template");
        Map<String, Object> replacements = new HashMap<>();
        replacements.put(CliRag.KEY_FILE_SYSTEM, "<fs>");
        replacements.put(FeatureField.KEY_WORKSPACE, "<workspace>");
        replacements.put(FeatureField.KEY_SANDBOX_PATH, "<sandbox>");
        replacements.put(FeatureField.KEY_TERMINAL, "<terminal>");
        replacements.put(ProviderRequestService.KEY_PROVIDER.replaceFirst(ProviderRequestService.KEY_INTERNAL, ""), "<provider>");
        replacements.put(FeatureField.KEY_AGENTID, "<agent>");
        replacements.put(FeatureField.KEY_SYS, "<sys>");
        replacements.put(FeatureField.KEY_APP, "<app>");
        Map<String, Object> metadata = new HashMap<>();
        metadata.put(FeatureField.KEY_SANDBOX_PATH, "/tmp/sandbox");
        metadata.put(FeatureField.KEY_WORKSPACE, "/tmp/workspace");
        metadata.put(FeatureField.KEY_TERMINAL, "zsh");
        metadata.put(ProviderRequestService.KEY_PROVIDER, "provider-x");
        metadata.put(FeatureField.KEY_AGENTID, "agent-x");
        metadata.put(FeatureField.KEY_SYS, "linux");
        metadata.put(FeatureField.KEY_APP, "app-x");
        RagData data = data(metadata, "<fs>|<workspace>|<sandbox>|<terminal>|<provider>|<agent>|<sys>|<app>");

        rag.updateFileSystem(config(replacements), data);
        rag.updateWorkspace(config(replacements), data);
        rag.updateSandbox(config(replacements), data);
        rag.updateTerminal(config(replacements), data);
        rag.updateProvider(config(replacements), data);
        rag.updateAgent(config(replacements), data);
        rag.updateSys(config(replacements), data);
        rag.updateApp(config(replacements), data);

        assertEquals("sandbox-template|/tmp/workspace|/tmp/sandbox|zsh|provider-x|agent-x|linux|app-x", data.getPrompt());
    }

    @Test
    void sandboxPromptUpdateIsSkippedWithoutSandboxAndEmptyReplacementConfigIsNoOp() throws Exception {
        CliRag rag = new CliRag();
        Map<String, Object> metadata = new HashMap<>();
        RagData data = data(metadata, "<sandbox>");
        rag.updateSandbox(config(Map.of(FeatureField.KEY_SANDBOX_PATH, "<sandbox>")), data);
        assertEquals("<sandbox>", data.getPrompt());

        rag.updateFileSystem(config(Map.of()), data);
        rag.updateWorkspace(config(Map.of()), data);
        rag.updateTerminal(config(Map.of()), data);
        rag.updateProvider(config(Map.of()), data);
        rag.updateAgent(config(Map.of()), data);
        rag.updateSys(config(Map.of()), data);
        rag.updateApp(config(Map.of()), data);
        assertEquals("<sandbox>", data.getPrompt());

        rag.setTemplate4workspace("workspace-template");
        RagData workspaceData = data(metadata, "<fs>");
        rag.updateFileSystem(config(Map.of(CliRag.KEY_FILE_SYSTEM, "<fs>")), workspaceData);
        assertEquals("workspace-template", workspaceData.getPrompt());
    }
}
