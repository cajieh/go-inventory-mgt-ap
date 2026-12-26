package main

import (
	"log"
	"os"

	"inventory_management/internal/config"
	"inventory_management/inventory"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

//go:generate go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g main.go -o docs --outputTypes go --exclude docs

// @title Inventory Management API
// @version 1.0
// @description Manage stock and prices. Each IP can send five requests in a burst and one per second thereafter.
// @BasePath /api/v1
func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatal(err)
	}
	configureGin(cfg.Environment)

	// Driver errors can include the original DSN. Keep startup diagnostics
	// independent of the supplied credentials, including GORM's own logs.
	conn, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Invalid PostgreSQL configuration. Check DATABASE_URL or DB_* settings.")
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: stdlib.OpenDB(*conn)}), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		log.Fatal("Failed to connect to PostgreSQL. Check the server and database credentials.")
	}
	if err := db.AutoMigrate(&inventory.Item{}); err != nil {
		log.Fatal("Failed to migrate inventory.")
	}
	if err := seedDatabase(db); err != nil {
		log.Fatal("Failed to seed inventory.")
	}
	db = db.Session(&gorm.Session{Logger: logger.Default})
	log.Printf("Starting inventory API on port %s", cfg.Port)
	if err := inventory.NewRouter(db).Run(":" + cfg.Port); err != nil {
		log.Fatal("Failed to start server: ", err)
	}
}

func configureGin(environment string) {
	// Read GIN_MODE after loading .env, before creating the router.
	mode := gin.ReleaseMode
	if environment != "production" && os.Getenv(gin.EnvGinMode) == gin.DebugMode {
		mode = gin.DebugMode
	}
	gin.SetMode(mode)
}

func seedDatabase(db *gorm.DB) error {
	var count int64
	if err := db.Model(&inventory.Item{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	items := []inventory.Item{
		{Name: "Laptop", Stock: 10, Price: 999.99},
		{Name: "Smartphone", Stock: 20, Price: 699.99},
		{Name: "Headphones", Stock: 15, Price: 199.99},
		{Name: "Keyboard", Stock: 25, Price: 89.99},
		{Name: "Mouse", Stock: 30, Price: 49.99},
		{Name: "Monitor", Stock: 12, Price: 299.99},
		{Name: "Webcam", Stock: 18, Price: 79.99},
		{Name: "Printer", Stock: 7, Price: 149.99},
		{Name: "Tablet", Stock: 5, Price: 399.99},
		{Name: "Smartwatch", Stock: 14, Price: 249.99},
		{Name: "External Hard Drive", Stock: 8, Price: 119.99},
		{Name: "USB Flash Drive", Stock: 50, Price: 19.99},
		{Name: "Router", Stock: 6, Price: 89.99},
		{Name: "Projector", Stock: 3, Price: 499.99},
		{Name: "Bluetooth Speaker", Stock: 22, Price: 129.99},
		{Name: "Gaming Console", Stock: 11, Price: 499.99},
		{Name: "Camera", Stock: 4, Price: 599.99},
		{Name: "Fitness Tracker", Stock: 16, Price: 99.99},
		{Name: "Drone", Stock: 2, Price: 899.99},
		{Name: "VR Headset", Stock: 9, Price: 399.99},
	}
	return db.Create(&items).Error
}
