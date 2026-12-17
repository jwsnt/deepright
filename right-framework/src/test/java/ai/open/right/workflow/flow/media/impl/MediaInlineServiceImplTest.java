package ai.open.right.workflow.flow.media.impl;

import ai.open.right.workflow.flow.file.FileStore;
import ai.open.right.workflow.flow.media.MediaInlineData;
import org.easymock.EasyMock;
import org.junit.Assert;
import org.junit.Test;

public class MediaInlineServiceImplTest {

    @Test
    public void test() throws Exception {
        FileStore fileStore = EasyMock.createMock(FileStore.class);
        MediaInlineServiceImpl mediaInlineService = new MediaInlineServiceImpl();
        mediaInlineService.setFileStore(fileStore);
        mediaInlineService.init();
        Assert.assertEquals(fileStore, mediaInlineService.getFileStore());
    }

    @Test
    public void testInit() throws Exception {
        FileStore fileStore = EasyMock.createMock(FileStore.class);
        MediaInlineServiceImpl.InitConfig initConfig = new MediaInlineServiceImpl.InitConfig();
        initConfig.setFileStore(fileStore);
        MediaInlineServiceImpl mediaInlineService = MediaInlineServiceImpl.class.cast(initConfig.mediaInlineService());
        Assert.assertEquals(fileStore, mediaInlineService.getFileStore());
    }

    @Test
    public void testSvgMediaTypeUsesSvgSuffix() throws Exception {
        TestMediaInlineService mediaInlineService = new TestMediaInlineService();
        mediaInlineService.init();

        MediaInlineData data = MediaInlineData.builder()
                .mediaType("image/svg+xml")
                .data("PHN2Zz48L3N2Zz4=")
                .build();

        Assert.assertEquals(".svg", mediaInlineService.suffix(data));
    }

    @Test
    public void testSvgMediaTypeWithParametersUsesSvgSuffix() throws Exception {
        TestMediaInlineService mediaInlineService = new TestMediaInlineService();
        mediaInlineService.init();

        MediaInlineData data = MediaInlineData.builder()
                .mediaType("image/svg+xml; charset=utf-8")
                .data("PHN2Zz48L3N2Zz4=")
                .build();

        Assert.assertEquals(".svg", mediaInlineService.suffix(data));
    }

    private static class TestMediaInlineService extends MediaInlineServiceImpl {
        private String suffix(MediaInlineData mediaInlineData) throws Exception {
            return buildSuffix(mediaInlineData, null);
        }
    }
}
