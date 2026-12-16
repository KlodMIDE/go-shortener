package main

import (
	"crypto/rand"
	"errors"
	"log"
	"net/http"
	"time"

	"shortener/internal/app"
)

const address = "localhost:8080"

func main() {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		log.Fatalf("Не удалось создать ключ для cookie: %v", err)
	}

	server := &http.Server{
		Addr:              address,
		Handler:           app.New("http://"+address, secret),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("Сервис сокращения ссылок — http://%s (остановка по Ctrl+C)", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Ошибка HTTP-сервера: %v", err)
	}
}
