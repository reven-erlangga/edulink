package com.edulink.finance.shared;

import com.edulink.finance.config.FinanceProperties;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.regex.Pattern;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.stereotype.Component;

@Component
public class JwtTokenVerifier {
    private static final Pattern UUID_PATTERN = Pattern.compile(
            "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$");
    private final FinanceProperties properties;
    private final ObjectMapper mapper = new ObjectMapper();

    public JwtTokenVerifier(FinanceProperties properties) {
        this.properties = properties;
    }

    public AuthUser verify(String token) {
        try {
            String[] parts = token.split("\\.");
            if (parts.length != 3) {
                throw unauthorized();
            }
            Base64.Decoder decoder = Base64.getUrlDecoder();
            JsonNode header = mapper.readTree(decoder.decode(parts[0]));
            if (!"HS256".equals(header.path("alg").asText())) {
                throw unauthorized();
            }
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(properties.getJwt().getSecret().getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            byte[] expected = mac.doFinal((parts[0] + "." + parts[1]).getBytes(StandardCharsets.UTF_8));
            byte[] provided = decoder.decode(parts[2]);
            if (!MessageDigest.isEqual(expected, provided)) {
                throw unauthorized();
            }
            JsonNode claims = mapper.readTree(decoder.decode(parts[1]));
            long now = Instant.now().getEpochSecond();
            if (!claims.has("exp") || now > claims.path("exp").asLong() + properties.getJwt().getLeewaySeconds()) {
                throw unauthorized();
            }
            if (claims.has("nbf") && now + properties.getJwt().getLeewaySeconds() < claims.path("nbf").asLong()) {
                throw unauthorized();
            }
            String issuer = properties.getJwt().getIssuer();
            if (issuer != null && !issuer.isBlank() && !issuer.equals(claims.path("iss").asText())) {
                throw unauthorized();
            }
            String audience = properties.getJwt().getAudience();
            if (audience != null && !audience.isBlank() && !audienceMatches(claims.get("aud"), audience)) {
                throw unauthorized();
            }
            String typ = claims.path("typ").asText("");
            if (!typ.isBlank() && !"access".equals(typ)) {
                throw unauthorized();
            }
            String sub = claims.path("sub").asText("");
            if (!UUID_PATTERN.matcher(sub).matches()) {
                throw unauthorized();
            }
            String org = firstNonBlank(text(claims, "org"), text(claims, "org_id"), text(claims, "organization_id"));
            if (org.isBlank() || !UUID_PATTERN.matcher(org).matches()) {
                throw unauthorized();
            }
            List<String> roles = claimList(claims, "roles", "role");
            if (roles.isEmpty()) {
                roles = List.of("user");
            }
            List<String> schools = claimList(claims, "schools", "accessible_schools", "school_ids");
            List<String> classes = claimList(claims, "classes", "class_ids", "taught_classes", "homeroom_classes");
            String role = text(claims, "role");
            if (!role.isBlank() && !roles.contains(role)) {
                List<String> merged = new ArrayList<>(roles);
                merged.add(role);
                roles = List.copyOf(merged);
            }
            String name = firstNonBlank(text(claims, "name"), text(claims, "full_name"));
            if (name.isBlank()) {
                name = "Pengguna";
            }
            return new AuthUser(sub, org, text(claims, "email"), name, roles, schools, classes);
        } catch (ApiException ex) {
            throw ex;
        } catch (Exception ex) {
            throw unauthorized();
        }
    }

    private ApiException unauthorized() {
        return ApiException.unauthorized("token autentikasi tidak valid atau kedaluwarsa");
    }

    private static String text(JsonNode claims, String key) {
        JsonNode node = claims.get(key);
        return node != null && node.isTextual() ? node.asText().trim() : "";
    }

    private static String firstNonBlank(String... values) {
        for (String value : values) {
            if (value != null && !value.isBlank()) {
                return value;
            }
        }
        return "";
    }

    private static List<String> claimList(JsonNode claims, String... keys) {
        Set<String> out = new LinkedHashSet<>();
        for (String key : keys) {
            JsonNode node = claims.get(key);
            if (node == null) {
                continue;
            }
            if (node.isArray()) {
                for (JsonNode item : node) {
                    if (item.isTextual() && !item.asText().isBlank()) {
                        out.add(item.asText().trim().toLowerCase());
                    }
                }
            } else if (node.isTextual()) {
                for (String part : node.asText().split(",")) {
                    if (!part.isBlank()) {
                        out.add(part.trim().toLowerCase());
                    }
                }
            }
        }
        return List.copyOf(out);
    }

    private static boolean audienceMatches(JsonNode aud, String expected) {
        if (aud == null) {
            return false;
        }
        if (aud.isTextual()) {
            return expected.equals(aud.asText());
        }
        if (aud.isArray()) {
            for (JsonNode item : aud) {
                if (item.isTextual() && expected.equals(item.asText())) {
                    return true;
                }
            }
        }
        return false;
    }
}
