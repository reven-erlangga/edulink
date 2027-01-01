// Command backfill copies backend users + user_roles into the auth database
// before login traffic switches to the auth service.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/edulink/auth/internal/feature/auth/data"
)

func main() {
	authDSN := strings.TrimSpace(os.Getenv("AUTH_DATABASE_URL"))
	sourceDSN := strings.TrimSpace(os.Getenv("BACKEND_TENANT_DATABASE_URL"))
	if sourceDSN == "" {
		sourceDSN = strings.TrimSpace(os.Getenv("AUTH_BACKFILL_SOURCE_URL"))
	}
	if authDSN == "" || sourceDSN == "" {
		fmt.Fprintln(os.Stderr, "AUTH_DATABASE_URL and BACKEND_TENANT_DATABASE_URL are required")
		os.Exit(2)
	}
	dryRun := strings.EqualFold(strings.TrimSpace(os.Getenv("AUTH_BACKFILL_DRY_RUN")), "true") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("AUTH_BACKFILL_DRY_RUN")), "1")
	for _, arg := range os.Args[1:] {
		if arg == "--dry-run" {
			dryRun = true
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	authPool, err := pgxpool.New(ctx, authDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect auth database: %v\n", err)
		os.Exit(1)
	}
	defer authPool.Close()
	if err := authPool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ping auth database: %v\n", err)
		os.Exit(1)
	}
	sourcePool, err := pgxpool.New(ctx, sourceDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect source tenant database: %v\n", err)
		os.Exit(1)
	}
	defer sourcePool.Close()
	if err := sourcePool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "ping source tenant database: %v\n", err)
		os.Exit(1)
	}
	stats, err := data.RunBackfill(ctx, authPool, sourcePool, dryRun)
	if err != nil {
		fmt.Fprintf(os.Stderr, "backfill failed: %v\n", err)
		os.Exit(1)
	}
	raw, _ := json.MarshalIndent(stats, "", "  ")
	fmt.Println(string(raw))
}
