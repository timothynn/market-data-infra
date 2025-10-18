.PHONY: help build up down restart logs clean test migrate backup restore

# Default target
help:
	@echo "Market Data Infrastructure - Available Commands"
	@echo "================================================"
	@echo "make build          - Build all Docker images"
	@echo "make up             - Start all services"
	@echo "make down           - Stop all services"
	@echo "make restart        - Restart all services"
	@echo "make logs           - View logs from all services"
	@echo "make logs-api       - View API Gateway logs"
	@echo "make logs-ingestion - View Ingestion Service logs"
	@echo "make logs-norm      - View Normalization Service logs"
	@echo "make ps             - List running services"
	@echo "make test           - Run tests"
	@echo "make clean          - Remove containers and volumes"
	@echo "make migrate        - Run database migrations"
	@echo "make backup         - Backup database"
	@echo "make restore        - Restore database from backup"
	@echo "make scale          - Scale services"
	@echo "make health         - Check service health"

# Build all images
build:
	@echo "Building Docker images..."
	docker-compose build

# Start all services
up:
	@echo "Starting services..."
	docker-compose up -d
	@echo "Waiting for services to be healthy..."
	@sleep 10
	@make health

# Stop all services
down:
	@echo "Stopping services..."
	docker-compose down

# Restart all services
restart:
	@echo "Restarting services..."
	docker-compose restart

# View all logs
logs:
	docker-compose logs -f

# View API Gateway logs
logs-api:
	docker-compose logs -f api-gateway

# View Ingestion Service logs
logs-ingestion:
	docker-compose logs -f ingestion-service

# View Normalization Service logs
logs-norm:
	docker-compose logs -f normalization-service

# View WebSocket Service logs
logs-ws:
	docker-compose logs -f websocket-service

# List running services
ps:
	docker-compose ps

# Clean up containers and volumes
clean:
	@echo "Cleaning up..."
	docker-compose down -v
	docker system prune -f

# Run tests
test:
	@echo "Running tests..."
	cd services/api-gateway && go test -v ./...
	cd services/ingestion && go test -v ./...
	cd services/normalization && go test -v ./...

# Database migrations
migrate:
	@echo "Running database migrations..."
	docker exec -i market-data-db psql -U admin -d marketdata < init-db.sql

# Backup database
backup:
	@echo "Backing up database..."
	@mkdir -p backups
	docker exec market-data-db pg_dump -U admin marketdata > backups/backup_$(shell date +%Y%m%d_%H%M%S).sql
	@echo "Backup completed: backups/backup_$(shell date +%Y%m%d_%H%M%S).sql"

# Restore database
restore:
	@echo "Restoring database from latest backup..."
	@if [ -z "$(file)" ]; then \
		file=$$(ls -t backups/*.sql | head -1); \
	else \
		file=$(file); \
	fi; \
	echo "Restoring from: $$file"; \
	cat $$file | docker exec -i market-data-db psql -U admin marketdata

# Scale services
scale:
	@echo "Scaling services..."
	docker-compose up -d --scale api-gateway=3 --scale ingestion-service=2

# Health check
health:
	@echo "Checking service health..."
	@echo "\n=== API Gateway ==="
	@curl -s http://localhost:8080/health | jq . || echo "API Gateway not responding"
	@echo "\n=== Prometheus ==="
	@curl -s http://localhost:9090/-/healthy || echo "Prometheus not responding"
	@echo "\n=== Grafana ==="
	@curl -s http://localhost:3000/api/health | jq . || echo "Grafana not responding"
	@echo "\n=== Database ==="
	@docker exec market-data-db pg_isready -U admin || echo "Database not responding"
	@echo "\n=== Redis ==="
	@docker exec market-data-cache redis-cli ping || echo "Redis not responding"

# Install dependencies
install:
	@echo "Installing Go dependencies..."
	cd services/api-gateway && go mod download
	cd services/ingestion && go mod download
	cd services/normalization && go mod download
	cd services/websocket && go mod download

# Format code
fmt:
	@echo "Formatting Go code..."
	cd services/api-gateway && go fmt ./...
	cd services/ingestion && go fmt ./...
	cd services/normalization && go fmt ./...
	cd services/websocket && go fmt ./...

# Lint code
lint:
	@echo "Linting Go code..."
	cd services/api-gateway && golangci-lint run || true
	cd services/ingestion && golangci-lint run || true
	cd services/normalization && golangci-lint run || true
	cd services/websocket && golangci-lint run || true

# Development mode (with hot reload)
dev:
	@echo "Starting in development mode..."
	docker-compose -f docker-compose.yml -f docker-compose.dev.yml up

# Production deployment
prod:
	@echo "Deploying to production..."
	docker-compose -f docker-compose.yml -f docker-compose.prod.yml up -d

# Monitor metrics
monitor:
	@echo "Opening monitoring dashboards..."
	@echo "Prometheus: http://localhost:9090"
	@echo "Grafana: http://localhost:3000 (admin/admin)"
	@xdg-open http://localhost:3000 2>/dev/null || open http://localhost:3000 2>/dev/null || echo "Please open http://localhost:3000 in your browser"

# Database shell
db-shell:
	docker exec -it market-data-db psql -U admin -d marketdata

# Redis shell
redis-shell:
	docker exec -it market-data-cache redis-cli

# View database stats
db-stats:
	@echo "Database Statistics:"
	@docker exec market-data-db psql -U admin -d marketdata -c "\
		SELECT \
			schemaname, \
			tablename, \
			pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size, \
			n_tup_ins AS inserts, \
			n_tup_upd AS updates, \
			n_tup_del AS deletes \
		FROM pg_stat_user_tables \
		ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;"

# Load test
load-test:
	@echo "Running load test..."
	@echo "Installing apache bench if needed..."
	@which ab > /dev/null || (echo "Please install apache2-utils (ab)" && exit 1)
	@echo "Testing API endpoint..."
	ab -n 1000 -c 10 http://localhost:8080/api/v1/market-data/AAPL/latest

# Performance test
perf-test:
	@echo "Running performance tests..."
	@echo "=== API Latency Test ==="
	for i in {1..10}; do \
		curl -w "\nTime: %{time_total}s\n" -s http://localhost:8080/api/v1/market-data/AAPL/latest > /dev/null; \
	done

# Show resource usage
resources:
	@echo "Resource Usage:"
	docker stats --no-stream

# Initialize project
init:
	@echo "Initializing project..."
	@mkdir -p services/{api-gateway,ingestion,normalization,websocket}
	@mkdir -p backups logs k8s
	@touch .env
	@echo "Project structure created"
	@echo "Please configure .env file with your API keys"

# Quick start (build + up + logs)
quick-start: build up
	@echo "\n=== Services Started ==="
	@make health
	@echo "\n=== Tailing logs (Ctrl+C to exit) ==="
	@make logs

# Full reset
reset: down clean build up
	@echo "Full reset completed"
	@make health
