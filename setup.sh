#!/bin/bash

# Market Data Infrastructure Setup Script
# This script automates the initial setup of the project

set -e  # Exit on error

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Function to print colored output
print_info() {
    echo -e "${BLUE}ℹ ${1}${NC}"
}

print_success() {
    echo -e "${GREEN}✓ ${1}${NC}"
}

print_warning() {
    echo -e "${YELLOW}⚠ ${1}${NC}"
}

print_error() {
    echo -e "${RED}✗ ${1}${NC}"
}

# Function to check if command exists
command_exists() {
    command -v "$1" >/dev/null 2>&1
}

# Banner
echo ""
echo "╔═══════════════════════════════════════════════════════════╗"
echo "║                                                           ║"
echo "║   Market Data Infrastructure Setup                       ║"
echo "║   Cloud-Native Market Data Platform                      ║"
echo "║                                                           ║"
echo "╚═══════════════════════════════════════════════════════════╝"
echo ""

# Check prerequisites
print_info "Checking prerequisites..."

if ! command_exists docker; then
    print_error "Docker is not installed. Please install Docker first."
    exit 1
fi
print_success "Docker found: $(docker --version)"

if ! command_exists docker-compose; then
    print_error "Docker Compose is not installed. Please install Docker Compose first."
    exit 1
fi
print_success "Docker Compose found: $(docker-compose --version)"

if ! command_exists go; then
    print_warning "Go is not installed. It's needed for local development."
else
    print_success "Go found: $(go version)"
fi

# Create directory structure
print_info "Creating directory structure..."
mkdir -p services/{api-gateway,ingestion,normalization,websocket}
mkdir -p backups logs k8s
print_success "Directory structure created"

# Copy .env template
if [ ! -f .env ]; then
    print_info "Creating .env file from template..."
    if [ -f .env.template ]; then
        cp .env.template .env
        print_success ".env file created"
        print_warning "Please edit .env file and add your API keys!"
    else
        print_warning ".env.template not found, skipping..."
    fi
else
    print_info ".env file already exists, skipping..."
fi

# Create go.mod files for each service
print_info "Setting up Go modules for services..."

# API Gateway
if [ ! -f services/api-gateway/go.mod ]; then
    cat > services/api-gateway/go.mod << 'EOF'
module github.com/market-data-infrastructure/api-gateway

go 1.21

require (
	github.com/go-chi/chi/v5 v5.0.10
	github.com/go-chi/cors v1.2.1
	github.com/go-redis/redis/v8 v8.11.5
	github.com/jackc/pgx/v5 v5.5.0
)
EOF
    print_success "Created go.mod for api-gateway"
fi

# Ingestion Service
if [ ! -f services/ingestion/go.mod ]; then
    cat > services/ingestion/go.mod << 'EOF'
module github.com/market-data-infrastructure/ingestion

go 1.21

require (
	github.com/go-redis/redis/v8 v8.11.5
	github.com/jackc/pgx/v5 v5.5.0
)
EOF
    print_success "Created go.mod for ingestion"
fi

# Normalization Service
if [ ! -f services/normalization/go.mod ]; then
    cat > services/normalization/go.mod << 'EOF'
module github.com/market-data-infrastructure/normalization

go 1.21

require (
	github.com/go-redis/redis/v8 v8.11.5
	github.com/jackc/pgx/v5 v5.5.0
)
EOF
    print_success "Created go.mod for normalization"
fi

# WebSocket Service
if [ ! -f services/websocket/go.mod ]; then
    cat > services/websocket/go.mod << 'EOF'
module github.com/market-data-infrastructure/websocket

go 1.21

require (
	github.com/go-redis/redis/v8 v8.11.5
	github.com/gorilla/websocket v1.5.1
)
EOF
    print_success "Created go.mod for websocket"
fi

# Create Dockerfiles
print_info "Creating Dockerfiles..."

for service in api-gateway ingestion normalization websocket; do
    if [ ! -f services/$service/Dockerfile ]; then
        cat > services/$service/Dockerfile << 'EOF'
# Multi-stage build
FROM golang:1.21-alpine AS builder

RUN apk add --no-cache git gcc musl-dev

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o service .

# Final stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates tzdata

WORKDIR /root/

COPY --from=builder /app/service .

EXPOSE 8080

CMD ["./service"]
EOF
        print_success "Created Dockerfile for $service"
    fi
done

# Check if source files need to be created
print_info "Checking service source files..."

services_ready=true
for service in api-gateway ingestion normalization websocket; do
    if [ ! -f services/$service/main.go ]; then
        print_warning "Missing main.go for $service"
        services_ready=false
    fi
done

if [ "$services_ready" = false ]; then
    print_warning "Some service source files are missing. Please add main.go files to service directories."
fi

# Ask user if they want to start services
echo ""
read -p "Do you want to build and start the services now? (y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    print_info "Building Docker images..."
    docker-compose build
    print_success "Build completed"
    
    print_info "Starting services..."
    docker-compose up -d
    print_success "Services started"
    
    print_info "Waiting for services to be healthy (30 seconds)..."
    sleep 30
    
    # Check service health
    print_info "Checking service health..."
    
    if curl -s http://localhost:8080/health > /dev/null 2>&1; then
        print_success "API Gateway is healthy"
    else
        print_warning "API Gateway is not responding yet"
    fi
    
    if docker exec market-data-db pg_isready -U admin > /dev/null 2>&1; then
        print_success "Database is healthy"
    else
        print_warning "Database is not responding yet"
    fi
    
    if docker exec market-data-cache redis-cli ping > /dev/null 2>&1; then
        print_success "Redis is healthy"
    else
        print_warning "Redis is not responding yet"
    fi
    
    # Display access information
    echo ""
    echo "╔═══════════════════════════════════════════════════════════╗"
    echo "║                  Services Running                         ║"
    echo "╚═══════════════════════════════════════════════════════════╝"
    echo ""
    echo "  📊 API Gateway:      http://localhost:8080"
    echo "  🔌 WebSocket:        ws://localhost:8081/ws"
    echo "  📈 Prometheus:       http://localhost:9090"
    echo "  📉 Grafana:          http://localhost:3000 (admin/admin)"
    echo ""
    echo "  📝 View logs:        docker-compose logs -f"
    echo "  🛑 Stop services:    docker-compose down"
    echo "  🔄 Restart:          docker-compose restart"
    echo ""
    
    # Open test client
    if [ -f test-client.html ]; then
        print_info "WebSocket test client available at: test-client.html"
        read -p "Open test client in browser? (y/n) " -n 1 -r
        echo
        if [[ $REPLY =~ ^[Yy]$ ]]; then
            if command_exists xdg-open; then
                xdg-open test-client.html
            elif command_exists open; then
                open test-client.html
            else
                print_info "Please open test-client.html manually in your browser"
            fi
        fi
    fi
fi

# Print next steps
echo ""
echo "╔═══════════════════════════════════════════════════════════╗"
echo "║                    Next Steps                             ║"
echo "╚═══════════════════════════════════════════════════════════╝"
echo ""
echo "1. Edit .env file with your API keys"
echo "2. Review docker-compose.yml configuration"
echo "3. Run 'make up' to start services"
echo "4. Run 'make health' to check service status"
echo "5. Test API: curl http://localhost:8080/api/v1/instruments"
echo "6. View logs: make logs"
echo "7. Access Grafana: http://localhost:3000"
echo ""
echo "📖 Full documentation: README.md"
echo "🆘 Need help? Run 'make help'"
echo ""

print_success "Setup complete! 🎉"
