# Market Data Infrastructure

A scalable, cloud-native market data infrastructure built with microservices architecture. Handles multiple data vendors, normalizes formats, and provides low-latency access via REST and WebSocket APIs.

## Architecture Overview

```
┌─────────────────┐
│  Data Vendors   │ (Alpha Vantage, IEX, Polygon, Binance)
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│   Ingestion     │ ─────► Redis (Pub/Sub)
│   Service       │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ Normalization   │
│   Service       │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│   PostgreSQL    │ (TimescaleDB)
│   + Redis       │
└────────┬────────┘
         │
    ┌────┴────┐
    ▼         ▼
┌────────┐ ┌──────────┐
│  API   │ │WebSocket │
│Gateway │ │ Service  │
└────────┘ └──────────┘
```

## Tech Stack

- **Language**: Go 1.21
- **Database**: PostgreSQL 15 with TimescaleDB extension
- **Cache/Pub-Sub**: Redis 7
- **Monitoring**: Prometheus + Grafana
- **Orchestration**: Docker & Docker Compose
- **API Framework**: Chi router

## Project Structure

```
market-data-infrastructure/
├── docker-compose.yml
├── init-db.sql
├── prometheus.yml
├── .env
├── services/
│   ├── api-gateway/
│   │   ├── Dockerfile
│   │   ├── main.go
│   │   ├── go.mod
│   │   └── go.sum
│   ├── ingestion/
│   │   ├── Dockerfile
│   │   ├── main.go
│   │   └── vendors/
│   ├── normalization/
│   │   ├── Dockerfile
│   │   └── main.go
│   └── websocket/
│       ├── Dockerfile
│       └── main.go
└── README.md
```

## Quick Start

### Prerequisites

- Docker 20.10+
- Docker Compose 2.0+
- 8GB RAM minimum
- Vendor API keys (Alpha Vantage, IEX Cloud, etc.)

### Step 1: Clone and Setup

```bash
# Create project directory
mkdir market-data-infrastructure
cd market-data-infrastructure

# Create directory structure
mkdir -p services/{api-gateway,ingestion,normalization,websocket}

# Create .env file
cat > .env << EOF
VENDOR_API_KEYS={"alphavantage":"YOUR_KEY","iex":"YOUR_KEY","polygon":"YOUR_KEY"}
POSTGRES_PASSWORD=secure_password
EOF
```

### Step 2: Build and Start Services

```bash
# Start all services
docker-compose up -d

# Check service health
docker-compose ps

# View logs
docker-compose logs -f api-gateway
```

### Step 3: Verify Installation

```bash
# Check API Gateway health
curl http://localhost:8080/health

# Get list of instruments
curl http://localhost:8080/api/v1/instruments

# Get latest market data for a symbol
curl http://localhost:8080/api/v1/market-data/AAPL/latest
```

## Service Endpoints

### API Gateway (Port 8080)

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/health` | GET | Health check |
| `/api/v1/instruments` | GET | List all instruments |
| `/api/v1/instruments/{symbol}` | GET | Get instrument details |
| `/api/v1/market-data/{symbol}` | GET | Get latest market data |
| `/api/v1/market-data/{symbol}/latest` | GET | Get latest quote |
| `/api/v1/market-data/{symbol}/historical` | GET | Get historical data |
| `/api/v1/quotes/{symbol}` | GET | Get real-time quote |
| `/metrics` | GET | Prometheus metrics |

### WebSocket Service (Port 8081)

```javascript
// Connect to WebSocket
const ws = new WebSocket('ws://localhost:8081/ws');

// Subscribe to symbol
ws.send(JSON.stringify({
  action: 'subscribe',
  symbols: ['AAPL', 'GOOGL']
}));

// Receive real-time updates
ws.onmessage = (event) => {
  const data = JSON.parse(event.data);
  console.log(data);
};
```

### Monitoring

- **Prometheus**: http://localhost:9090
- **Grafana**: http://localhost:3000 (admin/admin)

## API Examples

### Get Instruments

```bash
curl http://localhost:8080/api/v1/instruments
```

Response:
```json
[
  {
    "id": "uuid",
    "symbol": "AAPL",
    "exchange": "NASDAQ",
    "instrument_type": "stock",
    "name": "Apple Inc.",
    "currency": "USD"
  }
]
```

### Get Latest Market Data

```bash
curl http://localhost:8080/api/v1/market-data/AAPL/latest
```

Response:
```json
{
  "time": "2025-10-18T10:30:00Z",
  "instrument_id": "uuid",
  "open": 150.25,
  "high": 152.10,
  "low": 149.80,
  "close": 151.50,
  "volume": 45000000,
  "vwap": 151.20,
  "bid": 151.48,
  "ask": 151.52
}
```

### Get Historical Data

```bash
curl "http://localhost:8080/api/v1/market-data/AAPL/historical?start=2025-10-01T00:00:00Z&end=2025-10-18T00:00:00Z"
```

## Configuration

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `DATABASE_URL` | PostgreSQL connection string | - |
| `REDIS_URL` | Redis connection string | redis://redis:6379 |
| `VENDOR_API_KEYS` | JSON object with vendor API keys | - |
| `PORT` | Service port | 8080 |

### Scaling Services

Scale individual services:

```bash
# Scale ingestion service to 3 instances
docker-compose up -d --scale ingestion-service=3

# Scale API gateway to 5 instances
docker-compose up -d --scale api-gateway=5
```

## Development

### Building Individual Services

```bash
# Build API Gateway
cd services/api-gateway
docker build -t market-data-api-gateway .

# Build Ingestion Service
cd services/ingestion
docker build -t market-data-ingestion .
```

### Running Tests

```bash
# Run unit tests
cd services/api-gateway
go test ./...

# Run integration tests
docker-compose -f docker-compose.test.yml up --abort-on-container-exit
```

### Adding New Data Vendors

1. Create vendor adapter in `services/ingestion/vendors/`
2. Implement the `VendorAdapter` interface:

```go
type VendorAdapter interface {
    FetchQuote(symbol string) (*Quote, error)
    FetchHistorical(symbol string, start, end time.Time) ([]*OHLCV, error)
    Subscribe(symbols []string, callback func(*Quote))
}
```

3. Register vendor in ingestion service
4. Add vendor credentials to `.env`

## Monitoring and Observability

### Prometheus Metrics

- `market_data_requests_total` - Total API requests
- `market_data_latency_seconds` - Request latency
- `market_data_ingestion_rate` - Data ingestion rate
- `market_data_cache_hits_total` - Cache hit rate
- `market_data_errors_total` - Error count

### Grafana Dashboards

Import pre-built dashboards:
1. Access Grafana at http://localhost:3000
2. Go to Dashboards → Import
3. Use dashboard IDs:
   - PostgreSQL: 9628
   - Redis: 11835
   - Go Applications: 10826

### Logs

```bash
# View all logs
docker-compose logs -f

# View specific service logs
docker-compose logs -f api-gateway

# View last 100 lines
docker-compose logs --tail=100 ingestion-service
```

## Database Management

### Backup Database

```bash
docker exec market-data-db pg_dump -U admin marketdata > backup.sql
```

### Restore Database

```bash
cat backup.sql | docker exec -i market-data-db psql -U admin marketdata
```

### Query Performance

```sql
-- Check slow queries
SELECT query, calls, mean_exec_time, total_exec_time
FROM pg_stat_statements
ORDER BY mean_exec_time DESC
LIMIT 10;

-- Check table sizes
SELECT
    schemaname,
    tablename,
    pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)) AS size
FROM pg_tables
WHERE schemaname = 'public'
ORDER BY pg_total_relation_size(schemaname||'.'||tablename) DESC;
```

## Performance Optimization

### Redis Caching Strategy

- Latest quotes: 1 second TTL
- Historical data: 5 minutes TTL
- Instrument metadata: 1 hour TTL

### Database Indexes

Optimized for:
- Time-series queries (TimescaleDB hypertables)
- Symbol lookups
- Time range scans

### Load Testing

```bash
# Install Apache Bench
apt-get install apache2-utils

# Test API endpoint
ab -n 10000 -c 100 http://localhost:8080/api/v1/market-data/AAPL/latest
```

## Kubernetes Deployment

For production Kubernetes deployment:

```bash
# Generate Kubernetes manifests
kubectl create deployment api-gateway --image=market-data-api-gateway --dry-run=client -o yaml > k8s/api-gateway.yaml

# Apply manifests
kubectl apply -f k8s/

# Check deployment
kubectl get pods -n market-data
```

## Troubleshooting

### Services won't start

```bash
# Check logs
docker-compose logs

# Restart services
docker-compose restart

# Rebuild images
docker-compose up -d --build
```

### Database connection errors

```bash
# Check database is running
docker-compose ps postgres

# Check database logs
docker-compose logs postgres

# Test connection
docker exec -it market-data-db psql -U admin -d marketdata
```

### High latency

1. Check Redis cache hit rate
2. Verify database indexes
3. Check network latency to data vendors
4. Scale API gateway instances

## Security Considerations

- Use environment variables for secrets
- Enable TLS/SSL for production
- Implement API rate limiting
- Use API keys for authentication
- Regular security updates
- Network isolation between services

## License

MIT License

## Support

For issues and questions:
- Create an issue on GitHub
- Check documentation at `/docs`
- Contact: support@example.com
