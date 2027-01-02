package com.edulink.finance.config;

import org.springframework.boot.context.properties.ConfigurationProperties;

@ConfigurationProperties(prefix = "finance")
public class FinanceProperties {
    private String store = "jdbc";
    private Jwt jwt = new Jwt();
    private String secretKey = "dev-only-finance-aes-secret-change-me";
    private boolean allowProrate = true;
    private boolean allowBackdated = true;
    private String frontendUrl = "http://localhost:4321";
    private String webhookBasePath = "/webhooks/midtrans";
    private Midtrans midtrans = new Midtrans();

    public static class Jwt {
        private String secret = "dev-only-finance-jwt-secret-change-me";
        private String issuer = "edulink";
        private String audience = "";
        private long leewaySeconds = 0;
        private String introspectionUrl = "";
        private String introspectionClientId = "";
        private String introspectionClientSecret = "";
        private int introspectionTimeoutSeconds = 3;

        public String getSecret() { return secret; }
        public void setSecret(String secret) { this.secret = secret; }
        public String getIssuer() { return issuer; }
        public void setIssuer(String issuer) { this.issuer = issuer; }
        public String getAudience() { return audience; }
        public void setAudience(String audience) { this.audience = audience; }
        public long getLeewaySeconds() { return leewaySeconds; }
        public void setLeewaySeconds(long leewaySeconds) { this.leewaySeconds = leewaySeconds; }
        public String getIntrospectionUrl() { return introspectionUrl; }
        public void setIntrospectionUrl(String introspectionUrl) { this.introspectionUrl = introspectionUrl; }
        public String getIntrospectionClientId() { return introspectionClientId; }
        public void setIntrospectionClientId(String introspectionClientId) { this.introspectionClientId = introspectionClientId; }
        public String getIntrospectionClientSecret() { return introspectionClientSecret; }
        public void setIntrospectionClientSecret(String introspectionClientSecret) { this.introspectionClientSecret = introspectionClientSecret; }
        public int getIntrospectionTimeoutSeconds() { return introspectionTimeoutSeconds; }
        public void setIntrospectionTimeoutSeconds(int introspectionTimeoutSeconds) { this.introspectionTimeoutSeconds = introspectionTimeoutSeconds; }
    }

    public static class Midtrans {
        private String sandboxBase = "https://app.sandbox.midtrans.com";
        private String productionBase = "https://app.midtrans.com";
        private int timeoutSeconds = 12;
        private String environment = "sandbox";
        private String merchantId = "";
        private String clientKey = "";
        private String serverKey = "";

        public String getSandboxBase() { return sandboxBase; }
        public void setSandboxBase(String sandboxBase) { this.sandboxBase = sandboxBase; }
        public String getProductionBase() { return productionBase; }
        public void setProductionBase(String productionBase) { this.productionBase = productionBase; }
        public int getTimeoutSeconds() { return timeoutSeconds; }
        public void setTimeoutSeconds(int timeoutSeconds) { this.timeoutSeconds = timeoutSeconds; }
        public String getEnvironment() { return environment; }
        public void setEnvironment(String environment) { this.environment = environment; }
        public String getMerchantId() { return merchantId; }
        public void setMerchantId(String merchantId) { this.merchantId = merchantId; }
        public String getClientKey() { return clientKey; }
        public void setClientKey(String clientKey) { this.clientKey = clientKey; }
        public String getServerKey() { return serverKey; }
        public void setServerKey(String serverKey) { this.serverKey = serverKey; }
    }

    public String getStore() { return store; }
    public void setStore(String store) { this.store = store; }
    public Jwt getJwt() { return jwt; }
    public void setJwt(Jwt jwt) { this.jwt = jwt; }
    public String getSecretKey() { return secretKey; }
    public void setSecretKey(String secretKey) { this.secretKey = secretKey; }
    public boolean isAllowProrate() { return allowProrate; }
    public void setAllowProrate(boolean allowProrate) { this.allowProrate = allowProrate; }
    public boolean isAllowBackdated() { return allowBackdated; }
    public void setAllowBackdated(boolean allowBackdated) { this.allowBackdated = allowBackdated; }
    public String getFrontendUrl() { return frontendUrl; }
    public void setFrontendUrl(String frontendUrl) { this.frontendUrl = frontendUrl; }
    public String getWebhookBasePath() { return webhookBasePath; }
    public void setWebhookBasePath(String webhookBasePath) { this.webhookBasePath = webhookBasePath; }
    public Midtrans getMidtrans() { return midtrans; }
    public void setMidtrans(Midtrans midtrans) { this.midtrans = midtrans; }
}
