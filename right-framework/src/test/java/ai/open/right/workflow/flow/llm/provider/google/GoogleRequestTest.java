package ai.open.right.workflow.flow.llm.provider.google;

import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

public class GoogleRequestTest {

    @Test
    public void testGetResponseSchemaNullWhenUnset() {
        GoogleRequest googleRequest = new GoogleRequest();
        Assertions.assertNull(googleRequest.getResponseSchema());
    }

    @Test
    public void test() {
        GoogleRequest googleRequest = new GoogleRequest();
        googleRequest.setMaxOutputTokens(1024);
        googleRequest.setMediaResolution("LOW");
        googleRequest.setResponseModalities(List.of("HELLO"));
        googleRequest.setTopK(1);
        googleRequest.setTopP(2.0);
        Assertions.assertEquals(Integer.valueOf(1), googleRequest.getTopK());
        Assertions.assertEquals(Double.valueOf(2.0), googleRequest.getTopP());
        Assertions.assertEquals(Integer.valueOf(1024), googleRequest.getMaxOutputTokens());
        
        Map<String, Object> schema = new HashMap<>();
        schema.put("A", "B");
        googleRequest.setResponseSchema(schema);
        
        Map<String, Object> imgConfig = new HashMap<>();
        imgConfig.put("C", "D");
        googleRequest.setImageConfig(imgConfig);
        
        Assertions.assertEquals("LOW", googleRequest.getMediaResolution());
        Assertions.assertEquals("D", googleRequest.getImageConfig().get("C"));
        Assertions.assertEquals("B", googleRequest.getResponseSchema().get("A"));
        Assertions.assertEquals("HELLO", googleRequest.getResponseModalities().get(0));

        // imageConfig selects the image-model config subset and suppresses text-only options.
        Map<String, Object> configs = googleRequest.configs();
        Assertions.assertEquals(Set.of(
                GoogleRequestService.KEY_RESPONSE_MODALITIES,
                GoogleRequestService.KEY_THINKING_CONFIG,
                GoogleRequestService.KEY_IMAGE_CONFIG), configs.keySet());
        Assertions.assertEquals(List.of("HELLO"), configs.get(GoogleRequestService.KEY_RESPONSE_MODALITIES));
        Assertions.assertEquals(imgConfig, configs.get(GoogleRequestService.KEY_IMAGE_CONFIG));
        Assertions.assertNull(configs.get(GoogleRequestService.KEY_TEMPERATURE));
        Assertions.assertFalse(configs.containsKey(GoogleRequestService.KEY_RESPONSE_SCHEMA));
        Assertions.assertFalse(configs.containsKey(GoogleRequestService.KEY_RESPONSE_MIME_TYPE));
        Assertions.assertFalse(configs.containsKey(GoogleRequestService.KEY_MEDIA_RESOLUTION));
    }

    @Test
    public void testEmpty() {
        GoogleRequest googleRequest = new GoogleRequest();
        googleRequest.setTemperature(null);
        Assertions.assertNull(googleRequest.configs());
    }

    @Test
    public void testSetImageConfigMergesMutableMaps() {
        GoogleRequest googleRequest = new GoogleRequest();
        Map<String, Object> imageConfig = new HashMap<>();
        imageConfig.put("imageSize", "2K");
        googleRequest.setImageConfig(imageConfig);
        googleRequest.setImageConfig(Map.of("aspectRatio", "16:9"));
        googleRequest.setImageConfig(null);
        googleRequest.setImageConfig(Map.of());

        Assertions.assertEquals("2K", googleRequest.getImageConfig().get("imageSize"));
        Assertions.assertEquals("16:9", googleRequest.getImageConfig().get("aspectRatio"));
    }

    @Test
    public void testGetRepositoriesSceneExists() {
        GoogleRequest req = new GoogleRequest();
        req.setScene("S");
        req.setRepositories(new ArrayList<>(Arrays.asList("S")));
        Assertions.assertEquals(1, req.getRepositories().size());
    }

    @Test
    public void testConfigsFull() {
        GoogleRequest req = new GoogleRequest();
        req.setThinkingConfig(Map.of("think", "true"));
        req.setFrequencyPenalty(1.1);
        req.setPresencePenalty(1.2);
        req.setMimeType("text/plain");
        req.setSeed(123);
        req.setTemperature(0.5);
        req.setSafetySettings(List.of(Map.of("category", "HATE")));
        req.setToolsConfig(Map.of("tool", "test"));

        Map<String, Object> configs = req.configs();
        Assertions.assertNotNull(configs);
        Assertions.assertEquals(Map.of("think", "true"), configs.get(GoogleRequestService.KEY_THINKING_CONFIG));
        Assertions.assertEquals(1.1, configs.get(GoogleRequestService.KEY_FREQUENCY_PENALTY));
        Assertions.assertEquals(1.2, configs.get(GoogleRequestService.KEY_PRESENCE_PENALTY));
        Assertions.assertEquals("text/plain", configs.get(GoogleRequestService.KEY_MIMETYPE));
        Assertions.assertEquals(123, configs.get(GoogleRequestService.KEY_SEED));
        Assertions.assertEquals(0.5, configs.get(GoogleRequestService.KEY_TEMPERATURE));
        
        Assertions.assertEquals(List.of(Map.of("category", "HATE")), req.getSafetySettings());
        Assertions.assertEquals(Map.of("tool", "test"), req.getToolsConfig());
    }

    @Test
    public void testConfigsWithImageConfigKeepOnlySupportedImageModelOptions() {
        GoogleRequest req = new GoogleRequest();
        req.setImageConfig(Map.of("aspectRatio", "16:9", "imageSize", "2K"));
        req.setResponseModalities(List.of("TEXT", "IMAGE"));
        req.setThinkingConfig(Map.of("thinkingLevel", "high"));

        // Populate every option that must be excluded for image models.
        req.setMaxOutputTokens(100);
        req.setResponseSchema(Map.of("type", "object"));
        req.setFrequencyPenalty(0.1);
        req.setPresencePenalty(0.2);
        req.setMediaResolution("HIGH");
        req.setTemperature(0.3);
        req.setMimeType("application/json");
        req.setTopP(0.4);
        req.setTopK(5);
        req.setSeed(123);

        Map<String, Object> configs = req.configs();
        Assertions.assertEquals(Set.of(
                GoogleRequestService.KEY_RESPONSE_MODALITIES,
                GoogleRequestService.KEY_THINKING_CONFIG,
                GoogleRequestService.KEY_IMAGE_CONFIG), configs.keySet());
        Assertions.assertEquals(List.of("TEXT", "IMAGE"), configs.get(GoogleRequestService.KEY_RESPONSE_MODALITIES));
        Assertions.assertEquals(Map.of("thinkingLevel", "high"), configs.get(GoogleRequestService.KEY_THINKING_CONFIG));
        Assertions.assertEquals(Map.of("aspectRatio", "16:9", "imageSize", "2K"), configs.get(GoogleRequestService.KEY_IMAGE_CONFIG));
        Assertions.assertFalse(req.getUpscale());
    }

    @Test
    public void testConfigsWithoutImageConfigKeepNonImageOptions() {
        GoogleRequest req = new GoogleRequest();
        req.setTemperature(null);
        req.setResponseModalities(List.of("TEXT"));
        req.setThinkingConfig(Map.of("thinkingLevel", "high"));
        req.setMaxOutputTokens(100);
        req.setResponseSchema(Map.of("type", "object"));
        req.setFrequencyPenalty(0.1);
        req.setPresencePenalty(0.2);
        req.setMediaResolution("HIGH");
        req.setMimeType("application/json");
        req.setTopP(0.4);
        req.setTopK(5);
        req.setSeed(123);

        Map<String, Object> configs = req.configs();
        Assertions.assertEquals(Set.of(
                GoogleRequestService.KEY_RESPONSE_MODALITIES,
                GoogleRequestService.KEY_FREQUENCY_PENALTY,
                GoogleRequestService.KEY_MAX_OUTPUT_TOKENS,
                GoogleRequestService.KEY_PRESENCE_PENALTY,
                GoogleRequestService.KEY_MEDIA_RESOLUTION,
                GoogleRequestService.KEY_THINKING_CONFIG,
                GoogleRequestService.KEY_TEMPERATURE,
                GoogleRequestService.KEY_MIMETYPE,
                GoogleRequestService.KEY_TOP_P,
                GoogleRequestService.KEY_TOP_K,
                GoogleRequestService.KEY_SEED,
                GoogleRequestService.KEY_RESPONSE_MIME_TYPE,
                GoogleRequestService.KEY_RESPONSE_SCHEMA), configs.keySet());
        Assertions.assertEquals("application/json", configs.get(GoogleRequestService.KEY_RESPONSE_MIME_TYPE));
        Assertions.assertEquals(Map.of("type", "object"), configs.get(GoogleRequestService.KEY_RESPONSE_SCHEMA));
        Assertions.assertFalse(configs.containsKey(GoogleRequestService.KEY_IMAGE_CONFIG));
    }

    @Test
    public void testImageConfigIsTheBranchBoundaryAndEmptyImageConfigIsIgnored() {
        GoogleRequest req = new GoogleRequest();
        req.setTemperature(null);
        req.setResponseModalities(List.of("IMAGE"));
        req.setImageConfig(Map.of());

        Map<String, Object> configs = req.configs();
        Assertions.assertTrue(configs.containsKey(GoogleRequestService.KEY_RESPONSE_MODALITIES));
        Assertions.assertEquals(List.of("IMAGE"), configs.get(GoogleRequestService.KEY_RESPONSE_MODALITIES));
        Assertions.assertFalse(configs.containsKey(GoogleRequestService.KEY_IMAGE_CONFIG));

        req.setImageConfig(Map.of("imageSize", "1K"));
        configs = req.configs();
        Assertions.assertEquals(Set.of(
                GoogleRequestService.KEY_RESPONSE_MODALITIES,
                GoogleRequestService.KEY_THINKING_CONFIG,
                GoogleRequestService.KEY_IMAGE_CONFIG), configs.keySet());
        Assertions.assertEquals(Map.of("imageSize", "1K"), configs.get(GoogleRequestService.KEY_IMAGE_CONFIG));
    }

    @Test
    public void testUpscaleImageConfigRemovesAspectRatioAndPreservesOtherSettings() {
        GoogleRequest req = new GoogleRequest();
        Map<String, Object> original = Map.of(
                "task", "UPSCALE",
                "aspectRatio", "16:9",
                "imageSize", "4K",
                "background", "transparent");
        req.setImageConfig(original);
        req.setResponseModalities(List.of("IMAGE"));
        req.setThinkingConfig(Map.of("thinking_level", "medium"));

        Map<String, Object> configs = req.configs();
        Map<String, Object> actualImageConfig = (Map<String, Object>) configs.get(GoogleRequestService.KEY_IMAGE_CONFIG);
        Assertions.assertTrue(req.getUpscale());
        Assertions.assertEquals("UPSCALE", actualImageConfig.get("task"));
        Assertions.assertEquals("4K", actualImageConfig.get("imageSize"));
        Assertions.assertFalse(actualImageConfig.containsKey("background"));
        Assertions.assertFalse(actualImageConfig.containsKey("aspectRatio"));
        Assertions.assertEquals("transparent", original.get("background"), "The caller's map should not be modified");
        Assertions.assertEquals("16:9", original.get("aspectRatio"), "The caller's map should not be modified");
        Assertions.assertEquals(Map.of("thinking_level", "medium"), configs.get(GoogleRequestService.KEY_THINKING_CONFIG));
    }

    @Test
    public void testUpscaleImageConfigRemovesBackground() {
        GoogleRequest req = new GoogleRequest();
        req.setImageConfig(Map.of("task", "UPSCALE", "background", "transparent", "imageSize", "2K"));

        Map<String, Object> configs = req.configs();
        Map<String, Object> actualImageConfig = (Map<String, Object>) configs.get(GoogleRequestService.KEY_IMAGE_CONFIG);
        Assertions.assertFalse(actualImageConfig.containsKey("background"));
        Assertions.assertEquals("2K", actualImageConfig.get("imageSize"));
    }

    @Test
    public void testUpscaleTaskMatchingIsCaseInsensitive() {
        GoogleRequest req = new GoogleRequest();
        req.setImageConfig(Map.of("task", "upscale", "aspectRatio", "1:1", "imageSize", "2K"));

        Map<String, Object> configs = req.configs();
        Map<String, Object> actualImageConfig = (Map<String, Object>) configs.get(GoogleRequestService.KEY_IMAGE_CONFIG);
        Assertions.assertTrue(req.getUpscale());
        Assertions.assertFalse(actualImageConfig.containsKey("aspectRatio"));
        Assertions.assertEquals("2K", actualImageConfig.get("imageSize"));
    }

    @Test
    public void testConfigsWithOnlyOneField() {
        GoogleRequest req = new GoogleRequest();
        req.setTemperature(null);
        
        req.setMaxOutputTokens(100);
        Assertions.assertNotNull(req.configs());
        Assertions.assertEquals(100, req.configs().get(GoogleRequestService.KEY_MAX_OUTPUT_TOKENS));
        
        req.setMaxOutputTokens(null);
        req.setMediaResolution("HIGH");
        Assertions.assertNotNull(req.configs());
        Assertions.assertEquals("HIGH", req.configs().get(GoogleRequestService.KEY_MEDIA_RESOLUTION));
        
        req.setMediaResolution(null);
        req.setMimeType("image/png");
        Assertions.assertNotNull(req.configs());
        Assertions.assertEquals("image/png", req.configs().get(GoogleRequestService.KEY_MIMETYPE));
    }
}
