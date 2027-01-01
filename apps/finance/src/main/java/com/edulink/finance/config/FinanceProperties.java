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

        public String getSecret() { return secret; }
        public void setSecret(String secret) { this.secret = secret; }
        public String getIssuer() { return issuer; }
        public void setIssuer(String issuer) { this.issuer = issuer; }
        public String getAudience() { return audience; }
        public void setAudience(String audience) { this.audience = audience; }
        public long getLeewaySeconds() { return leewaySeconds; }
        public void setLeewaySeconds(long leewaySeconds) { this.leewaySeconds = leewaySeconds; }
    }

    public static class Midtrans {
        private String sandboxBase = "https://app.sandbox.midtrans.com";
        private String productionBase = "https://app.midtrans.com";
        private int timeoutSeconds = 12;

        public String getSandboxBase() { return sandboxBase; }
        public void setSandboxBase(String sandboxBase) { this.sandboxBase = sandboxBase; }
        public String getProductionBase() { return productionBase; }
        public void setProductionBase(String productionBase) { this.productionBase = productionBase; }
        public int getTimeoutSeconds() { return timeoutSeconds; }
        public void setTimeoutSeconds(int timeoutSeconds) { this.timeoutSeconds = timeoutSeconds; }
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
