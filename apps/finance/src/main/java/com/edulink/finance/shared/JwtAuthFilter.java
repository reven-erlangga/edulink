package com.edulink.finance.shared;

import com.fasterxml.jackson.databind.ObjectMapper;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.util.Map;
import org.springframework.http.MediaType;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;

@Component
public class JwtAuthFilter extends OncePerRequestFilter {
    private final JwtTokenVerifier verifier;
    private final ObjectMapper mapper = new ObjectMapper();

    public JwtAuthFilter(JwtTokenVerifier verifier) {
        this.verifier = verifier;
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        String path = request.getRequestURI();
        return "/healthz".equals(path)
                || path.startsWith("/webhooks/midtrans/")
                || "OPTIONS".equalsIgnoreCase(request.getMethod());
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain)
            throws ServletException, IOException {
        try {
            String header = request.getHeader("Authorization");
            if (header == null || header.isBlank()) {
                throw ApiException.unauthorized("token autentikasi wajib diisi");
            }
            String[] parts = header.trim().split("\\s+");
            if (parts.length != 2 || !"bearer".equalsIgnoreCase(parts[0]) || parts[1].isBlank()) {
                throw ApiException.unauthorized("format Authorization harus Bearer <token>");
            }
            AuthUser user = verifier.verify(parts[1]);
            request.setAttribute(AuthUser.ATTR, user);
            chain.doFilter(request, response);
        } catch (ApiException ex) {
            response.setStatus(ex.getStatus().value());
            response.setContentType(MediaType.APPLICATION_JSON_VALUE);
            mapper.writeValue(response.getWriter(),
                    Map.of("error", Map.of("code", ex.getCode(), "message", ex.getMessage())));
        }
    }
}
