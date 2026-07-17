package api

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/shreyash/vaurd-assignment/internal/db"
)

func Setup(app *fiber.App, store *db.Store) {
	app.Get("/health", func(c *fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	app.Get("/", func(c *fiber.Ctx) error {
		c.Set("Content-Type", "text/html")
		return c.SendString(dashboardHTML)
	})

	app.Get("/orders", func(c *fiber.Ctx) error {
		status := c.Query("status", "")
		limit, err := strconv.Atoi(c.Query("limit", "50"))
		if err != nil || limit <= 0 || limit > 200 {
			limit = 50
		}
		offset, err := strconv.Atoi(c.Query("offset", "0"))
		if err != nil || offset < 0 {
			offset = 0
		}

		orders, total, err := store.ListOrders(status, limit, offset)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": "failed to list orders",
			})
		}
		return c.JSON(fiber.Map{
			"orders": orders,
			"pagination": fiber.Map{
				"total":  total,
				"limit":  limit,
				"offset": offset,
			},
		})
	})
}
