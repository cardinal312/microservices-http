# Makefile
.PHONY: build up down logs clean test

build:
	@echo "Building all services..."
	docker-compose build

up:
	@echo "Starting all services..."
	docker-compose up -d
	@echo "Services are starting. Use 'make logs' to see logs."

down:
	@echo "Stopping all services..."
	docker-compose down

logs:
	@echo "Showing logs (Ctrl+C to exit)..."
	docker-compose logs -f

clean:
	@echo "Cleaning up..."
	docker-compose down -v --remove-orphans

test:
	@echo "Testing services..."
	@echo "Testing API Gateway..."
	@curl -s http://localhost:8080/health | jq . || echo "API Gateway not ready"
	@echo ""
	@echo "Testing Products Service..."
	@curl -s http://localhost:8081/health | jq . || echo "Products Service not ready"
	@echo ""
	@echo "Testing Orders Service..."
	@curl -s http://localhost:8082/health | jq . || echo "Orders Service not ready"

status:
	@echo "Service status:"
	@docker-compose ps

# Тестовые запросы
test-products:
	@echo "Testing products endpoints..."
	@echo "Creating product..."
	@curl -X POST http://localhost:8080/api/products \
		-H "Content-Type: application/json" \
		-d '{"name":"Laptop","price":999.99,"stock":10}' | jq .
	@echo ""
	@echo "Getting products..."
	@curl -s http://localhost:8080/api/products | jq .

test-orders:
	@echo "Testing orders endpoints..."
	@echo "Creating order..."
	@curl -X POST http://localhost:8080/api/orders \
		-H "Content-Type: application/json" \
		-d '{"product_id":"1","quantity":2,"customer_name":"John Doe"}' | jq .