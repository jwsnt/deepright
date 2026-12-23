package ai.deepright.integration;

import ai.deepright.feature.FeatureField;
import ai.open.right.integration.RightService;
import ai.open.right.integration.impl.RightServiceImpl;
import ai.open.right.workflow.flow.llm.provider.ProviderRequestService;
import lombok.Getter;
import lombok.Setter;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.BeanUtils;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Slf4j
public class SilentService extends RightServiceImpl {

    @Override
    protected RightTask buildMetadata(RightTask rightTask) throws Exception {
        // 静默
        rightTask.putMetadata(ProviderRequestService.KEY_INTERNAL + "printReason", false);
        rightTask.putMetadata(FeatureField.KEY_SILENT, true);
        return rightTask;
    }

    @ConditionalOnProperty(name = "integration.enable", havingValue = "true", matchIfMissing = false)
    @Configuration
    @Setter
    @Getter
    public static class SilentInitConfig extends InitConfig {

        @Bean
        @ConditionalOnMissingBean(value = RightService.class)
        public RightService rightService() throws Exception {
            SilentService rightService = new SilentService();
            BeanUtils.copyProperties(this, rightService);
            log.info("SilentService inited: timeout={}", rightService.getTimeout());
            return rightService;
        }
    }
}
