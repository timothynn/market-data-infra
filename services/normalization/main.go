package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NormalizationService struct {
	db    *pgxpool.Pool
	redis *redis.Client
	ctx   context.Context
}

type RawMarketData struct {
	VendorName string
	Symbol     string
	Timestamp  time.Time
	Open       float64
	High       float64
	Low        float64
	Close      float64
	Volume     int64
	Bid        float64
	Ask        float64
	BidSize    int64
	AskSize    int64
	Metadata   map[string]interface{}
}

type NormalizedData struct {
	Symbol       string
	Timestamp    time.Time
	Open         float64
	High         float64
	Low          float64
	Close        float64
	Volume       int64
	VWAP         float64
	Bid          float64
	Ask          float64
	QualityScore float64
	Sources      []string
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

	// Initialize service
	service := &NormalizationService{
		db:    db,
		redis: rdb,
		ctx:   ctx,
	}

	log.Println("Starting normalization service...")
	service.Start()
}

func (s *NormalizationService) Start() {
	// Subscribe to raw data channels
	pubsub := s.redis.PSubscribe(s.ctx, "raw-data:*")
	defer pubsub.Close()

	// Create ticker for batch processing
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	// Buffer for collecting raw data
	buffer := make(map[string][]*RawMarketData)

	for {
		select {
		case msg := <-pubsub.Channel():
			// Receive raw data from ingestion service
			var rawData RawMarketData
			if err := json.Unmarshal([]byte(msg.Payload), &rawData); err != nil {
				log.Printf("Error unmarshaling data: %v", err)
				continue
			}

			// Add to buffer
			buffer[rawData.Symbol] = append(buffer[rawData.Symbol], &rawData)
			log.Printf("Received raw data for %s from %s", rawData.Symbol, rawData.VendorName)

		case <-ticker.C:
			// Process buffered data
			for symbol, dataPoints := range buffer {
				if len(dataPoints) > 0 {
					go s.normalizeAndStore(symbol, dataPoints)
					delete(buffer, symbol)
				}
			}

		case <-s.ctx.Done():
			log.Println("Shutting down normalization service")
			return
		}
	}
}

func (s *NormalizationService) normalizeAndStore(symbol string, dataPoints []*RawMarketData) {
	if len(dataPoints) == 0 {
		return
	}

	// Normalize data from multiple vendors
	normalized := s.normalize(dataPoints)

	// Validate data quality
	qualityScore := s.calculateQualityScore(dataPoints)
	normalized.QualityScore = qualityScore

	// Store normalized data
	if err := s.storeNormalizedData(normalized); err != nil {
		log.Printf("Error storing normalized data for %s: %v", symbol, err)
		return
	}

	// Update cache
	if err := s.updateCache(normalized); err != nil {
		log.Printf("Error updating cache for %s: %v", symbol, err)
	}

	// Publish to WebSocket service
	if err := s.publishToWebSocket(normalized); err != nil {
		log.Printf("Error publishing to WebSocket for %s: %v", symbol, err)
	}

	log.Printf("Normalized and stored data for %s (quality: %.2f, sources: %d)",
		symbol, qualityScore, len(dataPoints))
}

func (s *NormalizationService) normalize(dataPoints []*RawMarketData) *NormalizedData {
	if len(dataPoints) == 0 {
		return nil
	}

	// Use weighted average based on vendor reliability
	weights := map[string]float64{
		"Alpha Vantage": 1.0,
		"Polygon.io":    1.2,
		"IEX Cloud":     1.1,
		"Binance":       1.0,
	}

	var totalWeight float64
	var weightedOpen, weightedHigh, weightedLow, weightedClose float64
	var weightedBid, weightedAsk float64
	var totalVolume int64
	sources := []string{}

	for _, dp := range dataPoints {
		weight := weights[dp.VendorName]
		if weight == 0 {
			weight = 1.0
		}

		totalWeight += weight
		weightedOpen += dp.Open * weight
		weightedHigh += dp.High * weight
		weightedLow += dp.Low * weight
		weightedClose += dp.Close * weight
		weightedBid += dp.Bid * weight
		weightedAsk += dp.Ask * weight
		totalVolume += dp.Volume
		sources = append(sources, dp.VendorName)
	}

	// Calculate VWAP (Volume Weighted Average Price)
	vwap := (weightedHigh + weightedLow + weightedClose) / (3 * totalWeight)

	return &NormalizedData{
		Symbol:    dataPoints[0].Symbol,
		Timestamp: time.Now(),
		Open:      weightedOpen / totalWeight,
		High:      weightedHigh / totalWeight,
		Low:       weightedLow / totalWeight,
		Close:     weightedClose / totalWeight,
		Volume:    totalVolume / int64(len(dataPoints)), // Average volume
		VWAP:      vwap,
		Bid:       weightedBid / totalWeight,
		Ask:       weightedAsk / totalWeight,
		Sources:   sources,
	}
}

func (s *NormalizationService) calculateQualityScore(dataPoints []*RawMarketData) float64 {
	if len(dataPoints) == 0 {
		return 0.0
	}

	score := 0.0

	// Factor 1: Number of sources (max 0.4)
	sourceScore := math.Min(float64(len(dataPoints))/5.0, 1.0) * 0.4

	// Factor 2: Data consistency (max 0.3)
	consistencyScore := s.calculateConsistency(dataPoints) * 0.3

	// Factor 3: Freshness (max 0.3)
	freshnessScore := s.calculateFreshness(dataPoints) * 0.3

	score = sourceScore + consistencyScore + freshnessScore

	return math.Min(score, 1.0)
}

func (s *NormalizationService) calculateConsistency(dataPoints []*RawMarketData) float64 {
	if len(dataPoints) < 2 {
		return 1.0
	}

	// Calculate coefficient of variation for close prices
	var sum, sumSquares float64
	for _, dp := range dataPoints {
		sum += dp.Close
		sumSquares += dp.Close * dp.Close
	}

	n := float64(len(dataPoints))
	mean := sum / n
	variance := (sumSquares / n) - (mean * mean)
	stdDev := math.Sqrt(variance)

	if mean == 0 {
		return 0.0
	}

	cv := stdDev / mean // Coefficient of variation

	// Lower CV = higher consistency
	// CV < 0.01 = excellent, CV > 0.05 = poor
	consistency := math.Max(0, 1.0-(cv/0.05))

	return consistency
}

func (s *NormalizationService) calculateFreshness(dataPoints []*RawMarketData) float64 {
	if len(dataPoints) == 0 {
		return 0.0
	}

	now := time.Now()
	var totalAge float64

	for _, dp := range dataPoints {
		age := now.Sub(dp.Timestamp).Seconds()
		totalAge += age
	}

	avgAge := totalAge / float64(len(dataPoints))

	// Age < 5s = 1.0, Age > 60s = 0.0
	freshness := math.Max(0, 1.0-(avgAge/60.0))

	return freshness
}

func (s *NormalizationService) storeNormalizedData(data *NormalizedData) error {
	// Get instrument ID
	var instrumentID string
	query := `SELECT id FROM instruments WHERE symbol = $1 LIMIT 1`
	err := s.db.QueryRow(s.ctx, query, data.Symbol).Scan(&instrumentID)
	if err != nil {
		return fmt.Errorf("instrument not found: %w", err)
	}

	// Insert normalized data
	insertQuery := `
		INSERT INTO normalized_market_data (
			time, instrument_id, open, high, low, close, 
			volume, vwap, bid, ask, quality_score
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`

	_, err = s.db.Exec(s.ctx, insertQuery,
		data.Timestamp, instrumentID,
		data.Open, data.High, data.Low, data.Close,
		data.Volume, data.VWAP, data.Bid, data.Ask,
		data.QualityScore,
	)

	return err
}

func (s *NormalizationService) updateCache(data *NormalizedData) error {
	// Cache latest data in Redis
	cacheKey := "latest:" + data.Symbol
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return err
	}

	return s.redis.Set(s.ctx, cacheKey, dataJSON, 5*time.Second).Err()
}

func (s *NormalizationService) publishToWebSocket(data *NormalizedData) error {
	// Publish to WebSocket channel
	dataJSON, err := json.Marshal(data)
	if err != nil {
		return err
	}

	channel := "normalized:" + data.Symbol
	return s.redis.Publish(s.ctx, channel, dataJSON).Err()
}
