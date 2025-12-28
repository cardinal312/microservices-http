// gateway/main.go
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gorilla/mux"
)

var (
	productsServiceURL = "http://products-service:8081"
	ordersServiceURL   = "http://orders-service:8082"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	if url := os.Getenv("PRODUCTS_SERVICE_URL"); url != "" {
		productsServiceURL = url
	}
	if url := os.Getenv("ORDERS_SERVICE_URL"); url != "" {
		ordersServiceURL = url
	}

	r := mux.NewRouter()

	// Health check агрегирует статусы всех сервисов
	r.HandleFunc("/health", healthCheck).Methods("GET")

	// API маршруты
	api := r.PathPrefix("/api").Subrouter()

	// Проксирование запросов к сервису продуктов
	api.HandleFunc("/products", proxyToService(productsServiceURL, "/products")).Methods("GET", "POST")
	api.HandleFunc("/products/{id}", proxyToService(productsServiceURL, "/products/{id}")).Methods("GET", "PUT", "DELETE")
	api.HandleFunc("/products/{id}/stock", proxyToService(productsServiceURL, "/products/{id}/stock")).Methods("PATCH")

	// Проксирование запросов к сервису заказов
	api.HandleFunc("/orders", proxyToService(ordersServiceURL, "/orders")).Methods("GET", "POST")
	api.HandleFunc("/orders/{id}", proxyToService(ordersServiceURL, "/orders/{id}")).Methods("GET")
	api.HandleFunc("/orders/{id}/status", proxyToService(ordersServiceURL, "/orders/{id}/status")).Methods("PATCH")

	// Aggregated endpoints
	api.HandleFunc("/dashboard", getDashboard).Methods("GET")

	// Middleware
	r.Use(loggingMiddleware)
	r.Use(jsonMiddleware)

	log.Printf("API Gateway starting on port %s", port)
	log.Printf("Products service: %s", productsServiceURL)
	log.Printf("Orders service: %s", ordersServiceURL)

	log.Fatal(http.ListenAndServe(":"+port, r))
}

// Проксирование запросов
func proxyToService(serviceURL, path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		target, _ := url.Parse(serviceURL)
		proxy := httputil.NewSingleHostReverseProxy(target)

		// Обновляем путь запроса
		r.URL.Path = strings.TrimPrefix(r.URL.Path, "/api")

		proxy.ServeHTTP(w, r)
	}
}

// Агрегированный health check
func healthCheck(w http.ResponseWriter, r *http.Request) {
	services := map[string]string{
		"products": productsServiceURL + "/health",
		"orders":   ordersServiceURL + "/health",
	}

	results := make(map[string]interface{})
	status := "healthy"

	for name, url := range services {
		resp, err := http.Get(url)
		if err != nil || resp.StatusCode != http.StatusOK {
			results[name] = map[string]string{"status": "unhealthy"}
			status = "degraded"
		} else {
			var serviceStatus map[string]interface{}
			json.NewDecoder(resp.Body).Decode(&serviceStatus)
			resp.Body.Close()
			results[name] = serviceStatus
		}
	}

	response := map[string]interface{}{
		"status":    status,
		"service":   "api-gateway",
		"timestamp": time.Now().Format(time.RFC3339),
		"services":  results,
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// Агрегированный endpoint для dashboard
func getDashboard(w http.ResponseWriter, r *http.Request) {
	type DashboardData struct {
		TotalProducts int `json:"total_products"`
		TotalOrders   int `json:"total_orders"`
	}

	var dashboard DashboardData

	// Получаем количество продуктов
	resp, err := http.Get(productsServiceURL + "/health")
	if err == nil && resp.StatusCode == http.StatusOK {
		var data map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&data)
		resp.Body.Close()
		if products, ok := data["products"].(float64); ok {
			dashboard.TotalProducts = int(products)
		}
	}

	// Получаем количество заказов
	resp, err = http.Get(ordersServiceURL + "/health")
	if err == nil && resp.StatusCode == http.StatusOK {
		var data map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&data)
		resp.Body.Close()
		if orders, ok := data["orders"].(float64); ok {
			dashboard.TotalOrders = int(orders)
		}
	}

	json.NewEncoder(w).Encode(dashboard)
}

// Middleware
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("[%s] %s %s %v", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start))
	})
}

func jsonMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}
