package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/jackc/pgx/v5/pgxpool"
)

type IngestionService struct {
	db       *pgxpool.Pool
	redis    *redis.Client
	vendors  map[string]VendorAdapter
	ctx      context.Context
}

type VendorAdapter interface {
	Name() string
	FetchQuote(symbol string) (*RawMarketData, error)
	FetchOHLCV(symbol string, interval string) (*RawMarketData, error)
}

type RawMarketData struct {
	VendorName   string
	Symbol       string
	Timestamp    time.Time
	Open         float64
	High         float64
	Low          float64
	Close        float64
	Volume       int64
	Bid          float64
	Ask          float64
	BidSize      int64
	AskSize      int64
	Metadata     map[string]interface{}
}

type AlphaVantageAdapter struct {
	apiKey string
}

type PolygonAdapter struct {
	apiKey string
}

func (a *AlphaVantageAdapter) Name() string {
	return "Alpha Vantage"
}

func (a *AlphaVantageAdapter) FetchQuote(symbol string) (*RawMarketData, error) {
	// Simulate API call - replace with actual HTTP request
	log.Printf("Fetching quote for %s from Alpha Vantage", symbol)
	
	// In production, make HTTP request to:
	// https://www.alphavantage.co/query?function=GLOBAL_QUOTE&symbol={symbol}&apikey={apiKey}
	
	return &RawMarketData{
		VendorName: "Alpha Vantage",
		Symbol:     symbol,
		Timestamp:  time.Now(),
		Open:       150.25,
		High:       152.10,
		Low:        149.80,
		Close:      151.50,
		Volume:     45000000,
		Bid:        151.48,
		Ask:        151.52,
		BidSize:    1000,
		AskSize:    1500,
		Metadata:   map[string]interface{}{"source": "alphavantage"},
	}, nil
}

func (a *AlphaVantageAdapter) FetchOHLCV(symbol string, interval string) (*RawMarketData, error) {
	return a.FetchQuote(symbol)
}

func (p *PolygonAdapter) Name() string {
	return "Polygon.io"
}

func (p *PolygonAdapter) FetchQuote(symbol string) (*RawMarketData, error) {
	log.Printf("Fetching quote for %s from Polygon.io", symbol)
	
	// In production, make HTTP request to:
	// https://api.polygon.io/v2/aggs/ticker/{symbol}/prev?apiKey={apiKey}
	
	return &RawMarketData{
		VendorName: "Polygon.io",
		Symbol:     symbol,
		Timestamp:  time.Now(),
		Open:       150.30,
		High:       152.15,
		Low:        149.75,
		Close:      151.55,
		Volume:     45100000,
		Bid:        151.50,
		Ask:        151.54,
		BidSize:    800,
		AskSize:    1200,
		Metadata:   map[string]interface{}{"source": "polygon"},
	}, nil
}

func (p *PolygonAdapter) FetchOHLCV(symbol string, interval string) (*RawMarketData, error) {
	return p.FetchQuote(symbol)
}

func main() {
	ctx := context.Background()

	// Initialize database connection
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is not set")
	}

	db, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Unable to connect to database: %v", err)
	}
	defer db.Close()

	// Initialize Redis connection
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379"
	}

	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Fatalf("Unable to parse Redis URL: %v", err)
	}

	rdb := redis.NewClient(opt)
	defer rdb.Close()

	// Parse vendor API keys
	vendorKeysJSON := os.Getenv("VENDOR_API_KEYS")
	vendorKeys := make(map[string]string)
	if vendorKeysJSON != "" {
		if err := json.Unmarshal([]byte(vendorKeysJSON), &vendorKeys); err != nil {
			log.Printf("Warning: Failed to parse VENDOR_API_KEYS: %v", err)
		}
	}

	// Initialize service
	service := &IngestionService{
		db:      db,
		redis:   rdb,
		vendors: make(map[string]VendorAdapter),
		ctx:     ctx,
	}

	// Register vendor adapters
	if key, ok := vendorKeys["alphavantage"]; ok {
		service.vendors["alphavantage"] = &AlphaVantageAdapter{apiKey: key}
		log.Println("Registered Alpha Vantage adapter")
	}

	if key, ok := vendorKeys["polygon"]; ok {
		service.vendors["polygon"] = &PolygonAdapter{apiKey: key}
		log.Println("Registered Polygon.io adapter")
	}

	// Start ingestion workers
	log.Println("Starting ingestion service...")
	service.Start()
}

func (s *IngestionService) Start() {
	// Get list of active instruments to track
	symbols := s.getActiveSymbols()
	
	log.Printf("Monitoring %d symbols", len(symbols))

	// Create ticker for periodic ingestion
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Ingest data for all symbols
			for _, symbol := range symbols {
				go s.ingestSymbol(symbol)
			}
		case <-s.ctx.Done():
			log.Println("Shutting down ingestion service")
			return
		}
	}
}

func (s *IngestionService) getActiveSymbols() []string {
	query := `
		SELECT symbol 
		FROM instruments 
		WHERE is_active = true
		LIMIT 100
	`

	rows, err := s.db.Query(s.ctx, query)
	if err != nil {
		log.Printf("Error fetching symbols: %v", err)
		return []string{"AAPL", "GOOGL"} // Fallback
	}
	defer rows.Close()

	symbols := []string{}
	for rows.Next() {
		var symbol string
		if err := rows.Scan(&symbol); err != nil {
			continue
		}
		symbols = append(symbols, symbol)
	}

	if len(symbols) == 0 {
		return []string{"AAPL", "GOOGL"} // Fallback
	}

	return symbols
}

func (s *IngestionService) ingestSymbol(symbol string) {
	// Fetch data from all vendors
	for vendorName, adapter := range s.vendors {
		data, err := adapter.FetchQuote(symbol)
		if err != nil {
			log.Printf("Error fetching %s from %s: %v", symbol, vendorName, err)
			continue
		}

		// Store raw data in database
		if err := s.storeRawData(data); err != nil {
			log.Printf("Error storing data for %s: %v", symbol, err)
			continue
		}

		// Publish to Redis for normalization service
		if err := s.publishToRedis(data); err != nil {
			log.Printf("Error publishing data for %s: %v", symbol, err)
			continue
		}

		log.Printf("Ingested %s from %s", symbol, vendorName)
	}
}

func (s *IngestionService) storeRawData(data *RawMarketData) error {
	// Get instrument ID
	var instrumentID string
	query := `SELECT id FROM instruments WHERE symbol = $1 LIMIT 1`
	err := s.db.QueryRow(s.ctx, query, data.Symbol).Scan(&instrumentID)
	if err != nil {
		return fmt.Errorf("instrument not found: %w", err)
	}

	// Get vendor ID
	var vendorID string
	query = `SELECT id FROM vendors WHERE name = $1 LIMIT 1`
	err = s.db.QueryRow(s.ctx, query, data.VendorName).Scan(&vendorID)
	if err != nil {
		return fmt.Errorf("vendor not found: %w", err)
	}

	// Insert market data
	metadataJSON, _ := json.Marshal(data.Metadata)
	
	insertQuery := `
		INSERT INTO market_data (
			time, instrument_id, vendor_id, open, high, low, close, 
			volume, bid, ask, bid_size, ask_size, metadata
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`

	_, err = s.db.Exec(s.ctx, insertQuery,
		data.Timestamp, instrumentID, vendorID,
		data.Open, data.High, data.Low, data.Close,
		data.Volume, data.Bid, data.Ask,
		data.BidSize, data.AskSize, metadataJSON,
	)

	return err
}

func (s *IngestionService) publishToRedis(data *RawMarketData) error {
	// Publish to Redis channel for normalization service
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return err
	}

	channel := fmt.Sprintf("raw-data:%s", data.Symbol)
	return s.redis.Publish(s.ctx, channel, dataJSON).Err()
}
