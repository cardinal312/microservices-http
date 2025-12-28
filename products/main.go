// products/main.go
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/mux"
)

var (
	products = map[string]Product{
		"1": {
			ID:        "1",
			Name:      "MacBook Pro",
			Price:     1999.99,
			Stock:     50,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
		"2": {
			ID:        "2",
			Name:      "iPhone 15",
			Price:     999.99,
			Stock:     100,
			CreatedAt: time.Now(),
			UpdatedAt: time.Now(),
		},
	}
	mu     sync.RWMutex
	nextID = 3
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	r := mux.NewRouter()

	// Маршруты
	r.HandleFunc("/products", getProducts).Methods("GET")
	r.HandleFunc("/products/{id}", getProduct).Methods("GET")
	r.HandleFunc("/products", createProduct).Methods("POST")
	r.HandleFunc("/products/{id}", updateProduct).Methods("PUT")
	r.HandleFunc("/products/{id}", deleteProduct).Methods("DELETE")
	r.HandleFunc("/products/{id}/stock", updateStock).Methods("PATCH")
	r.HandleFunc("/health", healthCheck).Methods("GET")

	// Middleware
	r.Use(loggingMiddleware)
	r.Use(jsonMiddleware)

	// Запуск сервера
	log.Printf("Products Service starting on port %s", port)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

// Обработчики
func getProducts(w http.ResponseWriter, r *http.Request) {
	mu.RLock()
	defer mu.RUnlock()

	productList := make([]Product, 0, len(products))
	for _, product := range products {
		productList = append(productList, product)
	}

	json.NewEncoder(w).Encode(productList)
}

func getProduct(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	mu.RLock()
	product, exists := products[id]
	mu.RUnlock()

	if !exists {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(product)
}

func createProduct(w http.ResponseWriter, r *http.Request) {
	var req CreateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	mu.Lock()
	id := fmt.Sprintf("%d", nextID)
	nextID++

	product := Product{
		ID:        id,
		Name:      req.Name,
		Price:     req.Price,
		Stock:     req.Stock,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	products[id] = product
	mu.Unlock()

	log.Printf("Created product: %s", id)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(product)
}

func updateProduct(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	mu.Lock()
	defer mu.Unlock()

	product, exists := products[id]
	if !exists {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	var req UpdateProductRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.Name != "" {
		product.Name = req.Name
	}
	if req.Price > 0 {
		product.Price = req.Price
	}
	if req.Stock >= 0 {
		product.Stock = req.Stock
	}

	product.UpdatedAt = time.Now()
	products[id] = product

	log.Printf("Updated product: %s", id)
	json.NewEncoder(w).Encode(product)
}

func deleteProduct(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	mu.Lock()
	defer mu.Unlock()

	if _, exists := products[id]; !exists {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	delete(products, id)
	log.Printf("Deleted product: %s", id)
	w.WriteHeader(http.StatusNoContent)
}

func updateStock(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	var req struct {
		Change int `json:"change"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	mu.Lock()
	defer mu.Unlock()

	product, exists := products[id]
	if !exists {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}

	newStock := product.Stock + req.Change
	if newStock < 0 {
		http.Error(w, "Insufficient stock", http.StatusBadRequest)
		return
	}

	product.Stock = newStock
	product.UpdatedAt = time.Now()
	products[id] = product

	log.Printf("Updated stock for product %s: %d", id, newStock)
	json.NewEncoder(w).Encode(product)
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{
		"status":    "healthy",
		"service":   "products-service",
		"timestamp": time.Now().Format(time.RFC3339),
		"products":  len(products),
	}
	json.NewEncoder(w).Encode(response)
}

// Middleware
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

func jsonMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}
