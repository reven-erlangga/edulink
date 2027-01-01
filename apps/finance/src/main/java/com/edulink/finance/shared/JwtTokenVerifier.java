package com.edulink.finance.shared;

import com.edulink.finance.config.FinanceProperties;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.regex.Pattern;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;

@Component
public class JwtTokenVerifier {
    private static final Pattern UUID_PATTERN = Pattern.compile(
            "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$");
    private final FinanceProperties properties;
    private final ObjectMapper mapper = new ObjectMapper();
    private final ConcurrentHashMap<String, CachedUser> cache = new ConcurrentHashMap<>();
    private final HttpClient http = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(3))
            .build();

    private record CachedUser(Instant expires, AuthUser user) {}

    public JwtTokenVerifier(FinanceProperties properties) {
        this.properties = properties;
    }

    public AuthUser verify(String token) {
        if (!looksLikeHs256(token)) {
            return verifyIntrospection(token);
        }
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


    private boolean looksLikeHs256(String token) {
        try {
            String[] parts = token.split("\\.");
            if (parts.length != 3) {
                return false;
            }
            Base64.Decoder decoder = Base64.getUrlDecoder();
            JsonNode header = mapper.readTree(decoder.decode(parts[0]));
            return "HS256".equals(header.path("alg").asText());
        } catch (Exception ex) {
            return false;
        }
    }

    private AuthUser verifyIntrospection(String token) {
        String url = properties.getJwt().getIntrospectionUrl();
        if (url == null || url.isBlank()) {
            throw unauthorized();
        }
        long now = Instant.now().getEpochSecond();
        CachedUser cached = cache.get(token);
        if (cached != null && cached.expires().getEpochSecond() > now) {
            return cached.user();
        }
        try {
            String form = "token=" + URLEncoder.encode(token, StandardCharsets.UTF_8);
            HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create(url.trim()))
                    .timeout(Duration.ofSeconds(Math.max(1, properties.getJwt().getIntrospectionTimeoutSeconds())))
                    .header("Content-Type", "application/x-www-form-urlencoded")
                    .header("Accept", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(form));
            String clientId = properties.getJwt().getIntrospectionClientId();
            if (clientId != null && !clientId.isBlank()) {
                String secret = properties.getJwt().getIntrospectionClientSecret();
                String basic = Base64.getEncoder().encodeToString(
                        (clientId + ":" + (secret == null ? "" : secret)).getBytes(StandardCharsets.UTF_8));
                builder.header("Authorization", "Basic " + basic);
            }
            HttpResponse<String> resp;
            try {
                resp = http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
            } catch (Exception ex) {
                throw new ApiException(HttpStatus.SERVICE_UNAVAILABLE, "AUTH_UNAVAILABLE", "layanan autentikasi tidak tersedia");
            }
            if (resp.statusCode() < 200 || resp.statusCode() >= 300) {
                throw new ApiException(HttpStatus.SERVICE_UNAVAILABLE, "AUTH_UNAVAILABLE", "layanan autentikasi tidak tersedia");
            }
            JsonNode data = mapper.readTree(resp.body());
            if (!data.path("active").asBoolean(false)) {
                throw unauthorized();
            }
            long exp = data.path("exp").asLong(0);
            if (exp > 0 && exp <= now) {
                throw unauthorized();
            }
            String sub = firstNonBlank(text(data, "sub"), text(data, "user_id"));
            if (!UUID_PATTERN.matcher(sub).matches()) {
                throw unauthorized();
            }
            String org = firstNonBlank(text(data, "org"), text(data, "org_id"), text(data, "organization_id"));
            if (!UUID_PATTERN.matcher(org).matches()) {
                throw unauthorized();
            }
            List<String> roles = claimList(data, "roles", "role");
            if (roles.isEmpty()) {
                roles = List.of("user");
            }
            String role = text(data, "role");
            if (!role.isBlank() && !roles.contains(role.toLowerCase())) {
                List<String> merged = new ArrayList<>(roles);
                merged.add(role.toLowerCase());
                roles = List.copyOf(merged);
            }
            List<String> schools = claimList(data, "schools", "accessible_schools", "school_ids");
            List<String> classes = claimList(data, "classes", "class_ids", "taught_classes", "homeroom_classes");
            String name = firstNonBlank(text(data, "name"), text(data, "full_name"));
            if (name.isBlank()) {
                name = "Pengguna";
            }
            AuthUser user = new AuthUser(sub, org, text(data, "email"), name, roles, schools, classes);
            long ttl = exp > 0 ? Math.min(30, exp - now) : 30;
            if (ttl > 0) {
                cache.put(token, new CachedUser(Instant.now().plusSeconds(ttl), user));
            }
            return user;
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
