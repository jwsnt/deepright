package ai.deepright.utils;

import java.util.Arrays;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

public class TemplateChecker {

    public static final Pattern PLACEHOLDER_PATTERN = Pattern.compile("\\$\\{[^}]+}");

    // Keep this registry in sync with literal Java replacements, configured RAG
    // markers, and hash placeholders in prompt and message resources.
    public static final String[] PLACEHOLDER = {
            "#agent",
            "#agentId",
            "#answer",
            "#app",
            "#artifact",
            "#base",
            "#browser",
            "#browser_hint",
            "#chat",
            "#code",
            "#config",
            "#content",
            "#creator",
            "#deadline",
            "#delay",
            "#deepright",
            "#description",
            "#device",
            "#dir",
            "#email",
            "#expired",
            "#feishu",
            "#file_system",
            "#filename",
            "#git",
            "#identity",
            "#image",
            "#important",
            "#improve",
            "#index",
            "#init",
            "#instructions",
            "#knowledge",
            "#knowledge_readonly",
            "#lastUpdate",
            "#limitUpdate",
            "#main",
            "#max",
            "#mcp",
            "#mcp_list",
            "#mcp_path",
            "#memory",
            "#mini_app",
            "#miniapp",
            "#model",
            "#name",
            "#options",
            "#origin",
            "#output",
            "#path",
            "#plan",
            "#plugin",
            "#plugins_dir",
            "#provider",
            "#query",
            "#read",
            "#recall",
            "#remote",
            "#router",
            "#rules",
            "#safety",
            "#sandbox_path",
            "#schema",
            "#schema_app",
            "#server",
            "#size",
            // The localized capacity message appends a literal "k" to #size.
            "#sizek",
            "#site",
            "#skill",
            "#skill_create",
            "#skill_extract",
            "#skill_usage",
            "#skills",
            "#soul",
            "#source",
            "#sys",
            "#target",
            "#team",
            "#terminal",
            "#thinking",
            "#timezone",
            "#tools",
            "#tools_cli",
            "#tools_list",
            "#tools_skill",
            "#user",
            "#verify",
            "#why",
            "#workspace",
            "#write",
            "#wsl"
    };

    public static final Pattern HASH_PATTERN = Pattern.compile(
            "(?i)(?<![A-Za-z0-9_])(?:"
                    + Arrays.stream(TemplateChecker.PLACEHOLDER)
                    .map(Pattern::quote)
                    .collect(Collectors.joining("|"))
                    + ")(?![A-Za-z0-9_])"
    );

    // True为未发现（没问题）
    public static Boolean check(String template) {
        return !TemplateChecker.HASH_PATTERN.matcher(template).find() && !TemplateChecker.PLACEHOLDER_PATTERN.matcher(template).find();
    }
}
