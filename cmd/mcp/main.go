package main

import (
	"context"
	"flag"
	"log"

	"subtrackr/internal/config"
	"subtrackr/internal/database"
	"subtrackr/internal/repository"
	"subtrackr/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	transport := flag.String("transport", "stdio", "MCP transport to serve: \"stdio\" (default, for local MCP clients) or \"http\" (streamable HTTP for remote agents, requires an API key)")
	port := flag.Int("port", 8081, "port to listen on with --transport http")
	flag.Parse()

	if *transport != "stdio" && *transport != "http" {
		log.Fatalf("unknown --transport %q: must be stdio or http", *transport)
	}

	cfg := config.Load()

	db, err := database.Initialize(cfg.DatabasePath)
	if err != nil {
		log.Fatal("Failed to initialize database:", err)
	}

	if err := database.RunMigrations(db); err != nil {
		log.Fatal("Failed to run migrations:", err)
	}

	subscriptionRepo := repository.NewSubscriptionRepository(db)
	settingsRepo := repository.NewSettingsRepository(db)
	exchangeRateRepo := repository.NewExchangeRateRepository(db)
	categoryRepo := repository.NewCategoryRepository(db)
	categoryService := service.NewCategoryService(categoryRepo)
	subscriptionService := service.NewSubscriptionService(subscriptionRepo, categoryService)
	settingsService := service.NewSettingsService(settingsRepo)
	currencyService := service.NewCurrencyService(exchangeRateRepo, settingsRepo)

	server := newMCPServer(subscriptionService, settingsService, currencyService)

	switch *transport {
	case "stdio":
		if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
			log.Fatal(err)
		}
	case "http":
		if err := serveStreamableHTTP(db, server, settingsService, *port); err != nil {
			log.Fatal(err)
		}
	}
}
