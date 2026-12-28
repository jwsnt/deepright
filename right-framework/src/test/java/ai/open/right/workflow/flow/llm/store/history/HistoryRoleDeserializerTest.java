package ai.open.right.workflow.flow.llm.store.history;

import ai.open.right.utils.JsonUtils;
import com.fasterxml.jackson.databind.JsonMappingException;
import com.fasterxml.jackson.databind.JsonNode;
import org.junit.Assert;
import org.junit.Test;

public class HistoryRoleDeserializerTest {

    @Test
    public void preservesLegacyIntegerRoleValues() throws Exception {
        Assert.assertEquals(History.ROLE_USER, readHistory("{\"role\":0}").getRole());
        Assert.assertEquals(History.ROLE_ASSISTANT, readHistory("{\"role\":1}").getRole());
        Assert.assertEquals(Integer.valueOf(27), readHistory("{\"role\":27}").getRole());
    }

    @Test
    public void mapsRoleNamesToHistoryConstants() throws Exception {
        Assert.assertEquals(History.ROLE_USER, readHistory("{\"role\":\"user\"}").getRole());
        Assert.assertEquals(History.ROLE_ASSISTANT, readHistory("{\"role\":\"assistant\"}").getRole());
    }

    @Test
    public void roleNameMappingIsCaseInsensitiveAndTrimsWhitespace() throws Exception {
        Assert.assertEquals(History.ROLE_USER, readHistory("{\"role\":\"  USER  \"}").getRole());
        Assert.assertEquals(History.ROLE_ASSISTANT, readHistory("{\"role\":\" Assistant \"}").getRole());
    }

    @Test
    public void preservesLegacyNumericStringParsing() throws Exception {
        Assert.assertEquals(History.ROLE_USER, readHistory("{\"role\":\"0\"}").getRole());
        Assert.assertEquals(History.ROLE_ASSISTANT, readHistory("{\"role\":\"1\"}").getRole());
        Assert.assertEquals(Integer.valueOf(-8), readHistory("{\"role\":\" -8 \"}").getRole());
    }

    @Test
    public void nullAndMissingRoleRemainNull() throws Exception {
        Assert.assertNull(readHistory("{\"role\":null}").getRole());
        Assert.assertNull(readHistory("{}").getRole());
    }

    @Test(expected = JsonMappingException.class)
    public void rejectsUnknownRoleStrings() throws Exception {
        readHistory("{\"role\":\"system\"}");
    }

    @Test(expected = JsonMappingException.class)
    public void rejectsNonIntegerNumberTokens() throws Exception {
        readHistory("{\"role\":1.5}");
    }

    @Test
    public void customDeserializerDoesNotAffectOtherIntegerFields() throws Exception {
        History history = readHistory("{\"role\":\"assistant\",\"type\":0}");

        Assert.assertEquals(History.ROLE_ASSISTANT, history.getRole());
        Assert.assertEquals(History.TYPE_QUERY, history.getType());
    }

    @Test
    public void serializationKeepsRoleAsIntegerForLegacyConsumers() throws Exception {
        History history = new History();
        history.setRole(History.ROLE_ASSISTANT);

        JsonNode serialized = JsonUtils.instance().readTree(JsonUtils.write(history));

        Assert.assertTrue(serialized.get("role").isIntegralNumber());
        Assert.assertEquals(History.ROLE_ASSISTANT.intValue(), serialized.get("role").intValue());
    }

    private History readHistory(String json) throws Exception {
        return JsonUtils.read(json, History.class);
    }
}
