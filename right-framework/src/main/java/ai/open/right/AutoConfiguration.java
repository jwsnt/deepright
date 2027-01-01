package ai.open.right;

import lombok.extern.slf4j.Slf4j;
import org.springframework.aop.interceptor.AsyncUncaughtExceptionHandler;
import org.springframework.boot.autoconfigure.AutoConfigureOrder;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.ComponentScan;
import org.springframework.context.annotation.PropertySource;
import org.springframework.context.annotation.PropertySources;
import org.springframework.core.Ordered;
import org.springframework.scheduling.annotation.AsyncConfigurer;
import org.springframework.scheduling.annotation.EnableAsync;
import org.springframework.scheduling.annotation.EnableScheduling;

import java.lang.reflect.Method;

@PropertySources({
        @PropertySource("classpath:right-global.properties"),
        @PropertySource("classpath:right-thread.properties")
})
@ComponentScan(basePackages = "ai.open.right")
@AutoConfigureOrder(Ordered.LOWEST_PRECEDENCE)
@EnableAsync(proxyTargetClass = true)
@EnableScheduling
@Slf4j
public class AutoConfiguration {

    @Bean
    @ConditionalOnMissingBean(AsyncConfigurer.class)
    public AsyncConfigurer asyncConfigurer() {
        if (log.isInfoEnabled()) {
            log.info("Init async configurer");
        }
        return new AsyncConfigurer() {
            @Override
            public AsyncUncaughtExceptionHandler getAsyncUncaughtExceptionHandler() {
                return new CustomerAsyncUncaughtExceptionHandler();
            }
        };
    }

    public static class CustomerAsyncUncaughtExceptionHandler implements AsyncUncaughtExceptionHandler {

        @Override
        public void handleUncaughtException(Throwable e, Method method, Object... params) {
            WorkflowException.dolog(e);
        }
    }
}
