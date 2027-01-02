package com.edulink.finance.feature.finance.infrastructure;

import com.edulink.finance.config.FinanceProperties;
import com.edulink.finance.feature.finance.application.PaymentGatewayClient;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.springframework.stereotype.Component;

@Component
public class MidtransHttpClient implements PaymentGatewayClient {
    private final FinanceProperties props;
    private final HttpClient http;
    private final ObjectMapper mapper = new ObjectMapper();

    public MidtransHttpClient(FinanceProperties props) {
        this.props = props;
        this.http = HttpClient.newBuilder()
                .connectTimeout(Duration.ofSeconds(Math.max(1, props.getMidtrans().getTimeoutSeconds())))
                .build();
    }

    private String base(boolean production) {
        return production ? props.getMidtrans().getProductionBase() : props.getMidtrans().getSandboxBase();
    }

    private String basicAuth(String serverKey) {
        return "Basic " + Base64.getEncoder().encodeToString((serverKey + ":").getBytes(StandardCharsets.UTF_8));
    }

    @Override
    public ValidationResult validateServerKey(String serverKey, boolean production) {
        try {
            HttpRequest req = HttpRequest.newBuilder(URI.create(base(production) + "/v2/edulink-key-check/status"))
                    .timeout(Duration.ofSeconds(Math.max(1, props.getMidtrans().getTimeoutSeconds())))
                    .header("Authorization", basicAuth(serverKey))
                    .header("Accept", "application/json")
                    .GET().build();
            HttpResponse<String> res = http.send(req, HttpResponse.BodyHandlers.ofString());
            if (res.statusCode() == 401) return new ValidationResult(false, "Server key ditolak Midtrans (401)");
            if (res.statusCode() == 200 || res.statusCode() == 404) return new ValidationResult(true, null);
            return new ValidationResult(false, "Midtrans merespons HTTP " + res.statusCode());
        } catch (Exception ex) {
            return new ValidationResult(false, "Tidak dapat terhubung ke Midtrans: " + ex.getClass().getSimpleName());
        }
    }

    @Override
    public Map<String, String> createSnapTransaction(String serverKey, boolean production, String orderId,
                                                     int grossAmount, String customerName, String itemTitle, String finishUrl) {
        try {
            Map<String, Object> payload = new LinkedHashMap<>();
            payload.put("transaction_details", Map.of("order_id", orderId, "gross_amount", grossAmount));
            payload.put("customer_details", Map.of("first_name", truncate(customerName == null ? "Siswa" : customerName, 50)));
            payload.put("item_details", List.of(Map.of(
                    "id", "BILL", "price", grossAmount, "quantity", 1,
                    "name", truncate(itemTitle == null ? "Tagihan sekolah" : itemTitle, 50))));
            payload.put("credit_card", Map.of("secure", true));
            if (finishUrl != null && !finishUrl.isBlank()) {
                payload.put("callbacks", Map.of("finish", finishUrl));
            }
            HttpRequest req = HttpRequest.newBuilder(URI.create(base(production) + "/snap/v1/transactions"))
                    .timeout(Duration.ofSeconds(Math.max(1, props.getMidtrans().getTimeoutSeconds())))
                    .header("Authorization", basicAuth(serverKey))
                    .header("Accept", "application/json")
                    .header("Content-Type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(mapper.writeValueAsString(payload)))
                    .build();
            HttpResponse<String> res = http.send(req, HttpResponse.BodyHandlers.ofString());
            if (res.statusCode() >= 400) {
                throw new RuntimeException("Midtrans menolak transaksi (HTTP " + res.statusCode() + ")");
            }
            JsonNode node = mapper.readTree(res.body());
            Map<String, String> out = new LinkedHashMap<>();
            if (node.hasNonNull("token")) out.put("token", node.get("token").asText());
            if (node.hasNonNull("redirect_url")) out.put("redirect_url", node.get("redirect_url").asText());
            return out;
        } catch (RuntimeException ex) {
            throw ex;
        } catch (Exception ex) {
            throw new RuntimeException(ex.getMessage(), ex);
        }
    }

    private static String truncate(String raw, int max) {
        String s = raw == null ? "" : raw;
        return s.length() <= max ? s : s.substring(0, max);
    }
}
