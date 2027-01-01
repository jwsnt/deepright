package ai.open.right;

import ch.qos.logback.classic.Level;
import ch.qos.logback.classic.Logger;
import ch.qos.logback.classic.spi.ILoggingEvent;
import ch.qos.logback.classic.spi.ThrowableProxy;
import ch.qos.logback.core.read.ListAppender;
import org.easymock.EasyMockRunner;
import org.junit.Assert;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.slf4j.LoggerFactory;
import org.springframework.boot.autoconfigure.condition.ConditionalOnMissingBean;
import org.springframework.scheduling.annotation.AsyncConfigurer;

import java.lang.reflect.Method;


@RunWith(EasyMockRunner.class)
public class AutoConfigurationTest {

    @Test
    public void testStaticInitialization() {
        try {
            new AutoConfiguration();
            Assert.assertTrue(true);
        } catch (RuntimeException e) {
            Assert.fail("Static initialization failed: " + e.getMessage());
        }
    }

    @Test
    public void testAsyncConfigurerUsesCustomerExceptionHandler() {
        AsyncConfigurer asyncConfigurer = new AutoConfiguration().asyncConfigurer();

        Assert.assertNotNull(asyncConfigurer);
        Assert.assertTrue(asyncConfigurer.getAsyncUncaughtExceptionHandler()
                instanceof AutoConfiguration.CustomerAsyncUncaughtExceptionHandler);
    }

    @Test
    public void testAsyncConfigurerLogsInitialization() {
        Logger logger = (Logger) LoggerFactory.getLogger(AutoConfiguration.class);
        ListAppender<ILoggingEvent> appender = new ListAppender<>();
        appender.start();
        Level oldLevel = logger.getLevel();
        logger.setLevel(Level.INFO);
        logger.addAppender(appender);
        try {
            new AutoConfiguration().asyncConfigurer();

            Assert.assertEquals(1, appender.list.size());
            ILoggingEvent event = appender.list.get(0);
            Assert.assertEquals(Level.INFO, event.getLevel());
            Assert.assertEquals("Init async configurer", event.getFormattedMessage());
        } finally {
            logger.detachAppender(appender);
            logger.setLevel(oldLevel);
        }
    }

    @Test
    public void testAsyncConfigurerIsConditionalOnMissingAsyncConfigurer() throws Exception {
        Method method = AutoConfiguration.class.getMethod("asyncConfigurer");
        ConditionalOnMissingBean condition = method.getAnnotation(ConditionalOnMissingBean.class);

        Assert.assertNotNull(condition);
        Assert.assertArrayEquals(new Class<?>[]{AsyncConfigurer.class}, condition.value());
    }

    @Test
    public void testCustomerExceptionHandlerLogsUncaughtAsyncException() throws Exception {
        Logger logger = (Logger) LoggerFactory.getLogger(WorkflowException.class);
        ListAppender<ILoggingEvent> appender = new ListAppender<>();
        appender.start();
        Level oldLevel = logger.getLevel();
        logger.setLevel(Level.ERROR);
        logger.addAppender(appender);
        try {
            IllegalStateException failure = new IllegalStateException("async failure");
            Method asyncMethod = AutoConfigurationTest.class.getDeclaredMethod("sampleAsyncMethod", String.class);

            new AutoConfiguration.CustomerAsyncUncaughtExceptionHandler()
                    .handleUncaughtException(failure, asyncMethod, "parameter");

            Assert.assertEquals(1, appender.list.size());
            ILoggingEvent event = appender.list.get(0);
            Assert.assertEquals(Level.ERROR, event.getLevel());
            Assert.assertEquals("async failure", event.getFormattedMessage());
            Assert.assertTrue(event.getThrowableProxy() instanceof ThrowableProxy);
            Assert.assertSame(failure, ((ThrowableProxy) event.getThrowableProxy()).getThrowable());
        } finally {
            logger.detachAppender(appender);
            logger.setLevel(oldLevel);
        }
    }

    private void sampleAsyncMethod(String parameter) {
        // Used to provide a representative @Async method to the exception handler.
    }
} 

