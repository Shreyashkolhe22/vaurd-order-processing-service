package main

import (
	"log"
	"os"

	"github.com/gofiber/fiber/v2"
	"github.com/nats-io/nats.go"
	"github.com/shreyash/vaurd-assignment/internal/api"
	"github.com/shreyash/vaurd-assignment/internal/consumer"
	"github.com/shreyash/vaurd-assignment/internal/db"
)

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	dbURL := getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orders?sslmode=disable")
	natsURL := getenv("NATS_URL", nats.DefaultURL)
	port := getenv("PORT", "8080")

	store, err := db.New(dbURL)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer store.Close()
	log.Println("connected to database")

	nc, err := nats.Connect(natsURL, nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1))
	if err != nil {
		log.Fatalf("failed to connect to NATS: %v", err)
	}
	defer nc.Close()
	log.Println("connected to NATS")

	if err := consumer.Start(nc, store); err != nil {
		log.Fatalf("failed to start consumer: %v", err)
	}

	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	api.Setup(app, store)

	log.Printf("HTTP server listening on :%s", port)
	if err := app.Listen(":" + port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
