package main

import (
	"log"
	"net/http"
	"time"

	"ocean-buoy-drift/internal/httpapi"
	"ocean-buoy-drift/internal/service"
	"ocean-buoy-drift/internal/store"
)

func main() {
	memStore := store.NewMemoryStore()
	realClock := &service.RealClock{}
	svc := service.NewService(memStore, realClock)
	handler := httpapi.NewHandler(svc)

	addr := ":8080"
	log.Printf("海洋浮标传感器漂移复核服务启动，监听 %s", addr)
	server := &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("服务启动失败: %v", err)
	}
}
