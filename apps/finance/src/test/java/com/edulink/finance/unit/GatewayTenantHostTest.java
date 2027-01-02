package com.edulink.finance.unit;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;

import com.edulink.finance.feature.finance.api.GatewayController;
import org.junit.jupiter.api.Test;

/**
 * Unit tests for tenant resolution in the finance gateway controller:
 * Host wins, X-Tenant-Host is a dev/test-only override, and production
 * profiles hard-block the header regardless of configuration.
 */
class GatewayTenantHostTest {

    @Test
    void hostTenantResolvesWithoutHeader() {
        assertEquals("demo", GatewayController.resolveTenantSlug("demo.edulink.id", null, false, false));
        assertEquals("demo", GatewayController.resolveTenantSlug("demo.localhost:4321", null, false, false));
        assertEquals("demo", GatewayController.resolveTenantSlug("guru.demo.localhost", null, false, false));
        assertEquals("yadika", GatewayController.resolveTenantSlug("belajar.yadika.edulink.id", null, false, false));
    }

    @Test
    void unknownHostsResolveToNull() {
        assertNull(GatewayController.resolveTenantSlug("edulink.id", null, false, false));
        assertNull(GatewayController.resolveTenantSlug("login.edulink.com", null, false, false));
        assertNull(GatewayController.resolveTenantSlug("www.edulink.id", null, false, false));
        assertNull(GatewayController.resolveTenantSlug("guru.edulink.id", null, false, false));
        assertNull(GatewayController.resolveTenantSlug("localhost:8108", null, false, false));
        assertNull(GatewayController.resolveTenantSlug(null, null, false, false));
        assertNull(GatewayController.resolveTenantSlug("", null, false, false));
    }

    @Test
    void spoofedTenantHostHeaderIgnoredByDefault() {
        assertEquals("demo", GatewayController.resolveTenantSlug("demo.edulink.id", "eviltenant", false, false));
        assertNull(GatewayController.resolveTenantSlug("login.edulink.com", "eviltenant", false, false));
    }

    @Test
    void tenantHostHeaderHonoredOnlyWhenEnabledAndNotProduction() {
        // Enabled (dev/test): bare slug header resolves.
        assertEquals("demo", GatewayController.resolveTenantSlug("localhost:8108", "demo", true, false));
        assertEquals("yadika", GatewayController.resolveTenantSlug("localhost:8108", "yadika.edulink.id", true, false));
        // Enabled but production profile: hard-blocked, Host wins / null.
        assertEquals("demo", GatewayController.resolveTenantSlug("demo.edulink.id", "eviltenant", true, true));
        assertNull(GatewayController.resolveTenantSlug("login.edulink.com", "eviltenant", true, true));
        assertNull(GatewayController.resolveTenantSlug(null, "eviltenant", true, true));
    }
}
