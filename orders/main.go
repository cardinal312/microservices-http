// orders/main.go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/mux"
)

var (
	orders = make(map[string]Order)
	mu     sync.RWMutex
	nextID = 1
)

var productsServiceURL = "http://products-service:8081"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8082"
	}

	if url := os.Getenv("PRODUCTS_SERVICE_URL"); url != "" {
		productsServiceURL = url
	}

	r := mux.NewRouter()

	// Маршруты
	r.HandleFunc("/orders", getOrders).Methods("GET")
	r.HandleFunc("/orders/{id}", getOrder).Methods("GET")
	r.HandleFunc("/orders", createOrder).Methods("POST")
	r.HandleFunc("/orders/{id}/status", updateOrderStatus).Methods("PATCH")
	r.HandleFunc("/health", healthCheck).Methods("GET")

	// Middleware
	r.Use(loggingMiddleware)
	r.Use(jsonMiddleware)

	log.Printf("Orders Service starting on port %s", port)
	log.Printf("Products service URL: %s", productsServiceURL)
	log.Fatal(http.ListenAndServe(":"+port, r))
}

// Обработчики
func getOrders(w http.ResponseWriter, r *http.Request) {
	mu.RLock()
	defer mu.RUnlock()

	orderList := make([]Order, 0, len(orders))
	for _, order := range orders {
		orderList = append(orderList, order)
	}

	json.NewEncoder(w).Encode(orderList)
}

func getOrder(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	mu.RLock()
	order, exists := orders[id]
	mu.RUnlock()

	if !exists {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}

	json.NewEncoder(w).Encode(order)
}

func createOrder(w http.ResponseWriter, r *http.Request) {
	var req CreateOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Получаем информацию о продукте
	product, err := getProductInfo(req.ProductID)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to get product: %v", err), http.StatusBadRequest)
		return
	}

	// Проверяем наличие товара
	if product.Stock < req.Quantity {
		http.Error(w, "Insufficient stock", http.StatusBadRequest)
		return
	}

	// Обновляем stock продукта
	if err := updateProductStock(req.ProductID, -req.Quantity); err != nil {
		http.Error(w, fmt.Sprintf("Failed to update stock: %v", err), http.StatusInternalServerError)
		return
	}

	// Создаем заказ
	mu.Lock()
	id := fmt.Sprintf("%d", nextID)
	nextID++

	order := Order{
		ID:           id,
		ProductID:    req.ProductID,
		ProductName:  product.Name,
		Quantity:     req.Quantity,
		TotalPrice:   product.Price * float64(req.Quantity),
		CustomerName: req.CustomerName,
		Status:       "pending",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	orders[id] = order
	mu.Unlock()

	log.Printf("Created order: %s for product: %s", id, req.ProductID)
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(order)
}

func updateOrderStatus(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id := vars["id"]

	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	mu.Lock()
	defer mu.Unlock()

	order, exists := orders[id]
	if !exists {
		http.Error(w, "Order not found", http.StatusNotFound)
		return
	}

	// Если отменяем заказ, возвращаем товар на склад
	if req.Status == "cancelled" && order.Status == "pending" {
		if err := updateProductStock(order.ProductID, order.Quantity); err != nil {
			log.Printf("Failed to return stock: %v", err)
		}
	}

	order.Status = req.Status
	order.UpdatedAt = time.Now()
	orders[id] = order

	log.Printf("Updated order %s status to: %s", id, req.Status)
	json.NewEncoder(w).Encode(order)
}

// Вспомогательные функции
func getProductInfo(productID string) (*ProductInfo, error) {
	resp, err := http.Get(fmt.Sprintf("%s/products/%s", productsServiceURL, productID))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("product not found or service unavailable")
	}

	var product ProductInfo
	if err := json.NewDecoder(resp.Body).Decode(&product); err != nil {
		return nil, err
	}

	return &product, nil
}

func updateProductStock(productID string, change int) error {
	reqBody := map[string]int{"change": change}
	jsonData, _ := json.Marshal(reqBody)

	resp, err := http.Post(
		fmt.Sprintf("%s/products/%s/stock", productsServiceURL, productID),
		"application/json",
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("failed to update stock: %s", string(body))
	}

	return nil
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	// Проверяем доступность сервиса продуктов
	_, err := http.Get(productsServiceURL + "/health")
	productsHealthy := err == nil

	mu.RLock()
	orderCount := len(orders)
	mu.RUnlock()

	response := map[string]interface{}{
		"status":           "healthy",
		"service":          "orders-service",
		"timestamp":        time.Now().Format(time.RFC3339),
		"orders":           orderCount,
		"products_service": productsHealthy,
	}

	status := http.StatusOK
	if !productsHealthy {
		response["status"] = "degraded"
		response["warning"] = "products service unavailable"
	}

	w.WriteHeader(status)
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
