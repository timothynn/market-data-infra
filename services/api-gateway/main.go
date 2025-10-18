package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-redis/redis/v8"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	db    *pgxpool.Pool
	redis *redis.Client
	router *chi.Mux
}

type MarketData struct {
	Time         time.Time `json:"time"`
	InstrumentID string    `json:"instrument_id"`
	Open         float64   `json:"open"`
	High         float64   `json:"high"`
	Low          float64   `json:"low"`
	Close        float64   `json:"close"`
	Volume       int64     `json:"volume"`
	VWAP         float64   `json:"vwap,omitempty"`
	Bid          float64   `json:"bid,omitempty"`
	Ask          float64   `json:"ask,omitempty"`
}

type Instrument struct {
	ID             string    `json:"id"`
	Symbol         string    `json:"symbol"`
	Exchange       string    `json:"exchange"`
	InstrumentType string    `json:"instrument_type"`
	Name           string    `json:"name"`
	Currency       string    `json:"currency"`
}

func main() {
	// Initialize database connection
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is not set")
	}

	db, err := pgxpool.New(context.Background(), dbURL)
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

	// Create server
	server := &Server{
		db:    db,
		redis: rdb,
		router: chi.NewRouter(),
	}

	// Setup middleware
	server.router.Use(middleware.Logger)
	server.router.Use(middleware.Recoverer)
	server.router.Use(middleware.RequestID)
	server.router.Use(middleware.RealIP)
	server.router.Use(middleware.Timeout(60 * time.Second))

	// CORS configuration
	server.router.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: false,
		MaxAge:           300,
	}))

	// Setup routes
	server.setupRoutes()

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Starting API Gateway on port %s", port)
	if err := http.ListenAndServe(":"+port, server.router); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func (s *Server) setupRoutes() {
	// Health check
	s.router.Get("/health", s.healthCheck)

	// API routes
	s.router.Route("/api/v1", func(r chi.Router) {
		// Instruments
		r.Get("/instruments", s.getInstruments)
		r.Get("/instruments/{symbol}", s.getInstrument)

		// Market data
		r.Get("/market-data/{symbol}", s.getMarketData)
		r.Get("/market-data/{symbol}/latest", s.getLatestMarketData)
		r.Get("/market-data/{symbol}/historical", s.getHistoricalMarketData)

		// Real-time quotes
		r.Get("/quotes/{symbol}", s.getQuote)
	})

	// Metrics endpoint
	s.router.Get("/metrics", s.getMetrics)
}

func (s *Server) healthCheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Check database
	if err := s.db.Ping(ctx); err != nil {
		http.Error(w, "Database unhealthy", http.StatusServiceUnavailable)
		return
	}

	// Check Redis
	if err := s.redis.Ping(ctx).Err(); err != nil {
		http.Error(w, "Redis unhealthy", http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"status": "healthy",
		"time":   time.Now().Format(time.RFC3339),
	})
}

func (s *Server) getInstruments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	query := `
		SELECT id, symbol, exchange, instrument_type, name, currency
		FROM instruments
		WHERE is_active = true
		ORDER BY symbol
		LIMIT 100
	`

	rows, err := s.db.Query(ctx, query)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	instruments := []Instrument{}
	for rows.Next() {
		var inst Instrument
		if err := rows.Scan(&inst.ID, &inst.Symbol, &inst.Exchange, &inst.InstrumentType, &inst.Name, &inst.Currency); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		instruments = append(instruments, inst)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(instruments)
}

func (s *Server) getInstrument(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	symbol := chi.URLParam(r, "symbol")

	var inst Instrument
	query := `
		SELECT id, symbol, exchange, instrument_type, name, currency
		FROM instruments
		WHERE symbol = $1 AND is_active = true
		LIMIT 1
	`

	err := s.db.QueryRow(ctx, query, symbol).Scan(
		&inst.ID, &inst.Symbol, &inst.Exchange, &inst.InstrumentType, &inst.Name, &inst.Currency,
	)
	if err != nil {
		http.Error(w, "Instrument not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inst)
}

func (s *Server) getLatestMarketData(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	symbol := chi.URLParam(r, "symbol")

	// Try cache first
	cacheKey := "latest:" + symbol
	cached, err := s.redis.Get(ctx, cacheKey).Result()
	if err == nil {
		var data MarketData
		if json.Unmarshal([]byte(cached), &data) == nil {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Cache", "HIT")
			json.NewEncoder(w).Encode(data)
			return
		}
	}

	// Cache miss, query database
	query := `
		SELECT nd.time, nd.instrument_id, nd.open, nd.high, nd.low, nd.close, nd.volume, nd.vwap, nd.bid, nd.ask
		FROM normalized_market_data nd
		JOIN instruments i ON nd.instrument_id = i.id
		WHERE i.symbol = $1
		ORDER BY nd.time DESC
		LIMIT 1
	`

	var data MarketData
	err = s.db.QueryRow(ctx, query, symbol).Scan(
		&data.Time, &data.InstrumentID, &data.Open, &data.High, &data.Low,
		&data.Close, &data.Volume, &data.VWAP, &data.Bid, &data.Ask,
	)
	if err != nil {
		http.Error(w, "Market data not found", http.StatusNotFound)
		return
	}

	// Cache for 1 second
	dataJSON, _ := json.Marshal(data)
	s.redis.Set(ctx, cacheKey, dataJSON, 1*time.Second)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Cache", "MISS")
	json.NewEncoder(w).Encode(data)
}

func (s *Server) getHistoricalMarketData(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	symbol := chi.URLParam(r, "symbol")

	// Parse query parameters
	startTime := r.URL.Query().Get("start")
	endTime := r.URL.Query().Get("end")

	query := `
		SELECT nd.time, nd.instrument_id, nd.open, nd.high, nd.low, nd.close, nd.volume, nd.vwap
		FROM normalized_market_data nd
		JOIN instruments i ON nd.instrument_id = i.id
		WHERE i.symbol = $1 AND nd.time >= $2 AND nd.time <= $3
		ORDER BY nd.time ASC
		LIMIT 1000
	`

	rows, err := s.db.Query(ctx, query, symbol, startTime, endTime)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	dataPoints := []MarketData{}
	for rows.Next() {
		var data MarketData
		if err := rows.Scan(&data.Time, &data.InstrumentID, &data.Open, &data.High, &data.Low, &data.Close, &data.Volume, &data.VWAP); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		dataPoints = append(dataPoints, data)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(dataPoints)
}

func (s *Server) getMarketData(w http.ResponseWriter, r *http.Request) {
	s.getLatestMarketData(w, r)
}

func (s *Server) getQuote(w http.ResponseWriter, r *http.Request) {
	s.getLatestMarketData(w, r)
}

func (s *Server) getMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("# HELP market_data_requests_total Total number of requests\n"))
	w.Write([]byte("# TYPE market_data_requests_total counter\n"))
	w.Write([]byte("market_data_requests_total 0\n"))
}
