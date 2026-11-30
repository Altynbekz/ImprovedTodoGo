package main

import (
	"Altyn/projectOne/internal"
	"Altyn/projectOne/internal/api"
	"Altyn/projectOne/internal/database"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file loaded, using environment variables")
	}

	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		log.Fatal("DB_URL environment variable is required")
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	log.Println("Connected to PostgreSQL")

	secretKey := os.Getenv("SECRET_KEY")
	if secretKey == "" {
		secretKey = "dev-secret-change-me"
		log.Println("WARNING: SECRET_KEY not set, using default dev secret")
	}

	cfg := &api.ApiConfig{
		Db:        database.New(db),
		SecretKey: secretKey,
	}

	server := http.Server{
		Addr:              ":8082",
		Handler:           internal.Middleware(internal.LoggingMiddleware(internal.TimeOutContext(10*time.Second, internal.NewRouter(cfg)))),
		ReadTimeout:       time.Second * 10,
		ReadHeaderTimeout: time.Second * 5,
		WriteTimeout:      time.Second * 15,
		IdleTimeout:       time.Minute,
	}

	log.Println("Server listening on http://localhost:8082")
	log.Fatal(server.ListenAndServe())
}
