package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"sync"

	"github.com/go-redis/redis/v8"
	"github.com/gorilla/websocket"
)

type WebSocketService struct {
	redis     *redis.Client
	clients   map[*Client]bool
	broadcast chan *Message
	register  chan *Client
	unregister chan *Client
	ctx       context.Context
	mu        sync.RWMutex
}

type Client struct {
	conn          *websocket.Conn
	send          chan []byte
	subscriptions map[string]bool
	mu            sync.RWMutex
}

type Message struct {
	Action  string   `json:"action"`
	Symbols []string `json:"symbols,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type MarketDataUpdate struct {
	Symbol       string  `json:"symbol"`
	Timestamp    string  `json:"timestamp"`
	Open         float64 `json:"open"`
	High         float64 `json:"high"`
	Low          float64 `json:"low"`
	Close        float64 `json:"close"`
	Volume       int64   `json:"volume"`
	VWAP         float64 `json:"vwap"`
	Bid          float64 `json:"bid"`
	Ask          float64 `json:"ask"`
	QualityScore float64 `json:"quality_score"`
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins in development
	},
}

func main() {
	ctx := context.Background()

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

	// Test Redis connection
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Unable to connect to Redis: %v", err)
	}

	// Initialize WebSocket service
	service := &WebSocketService{
		redis:      rdb,
		clients:    make(map[*Client]bool),
		broadcast:  make(chan *Message, 256),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		ctx:        ctx,
	}

	// Start the hub
	go service.run()

	// Start Redis subscriber
	go service.subscribeToRedis()

	// Setup HTTP routes
	http.HandleFunc("/ws", service.handleWebSocket)
	http.HandleFunc("/health", service.handleHealth)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8081"
	}

	log.Printf("WebSocket service starting on port %s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}

func (s *WebSocketService) run() {
	for {
		select {
		case client := <-s.register:
			s.mu.Lock()
			s.clients[client] = true
			s.mu.Unlock()
			log.Printf("Client connected. Total clients: %d", len(s.clients))

		case client := <-s.unregister:
			s.mu.Lock()
			if _, ok := s.clients[client]; ok {
				delete(s.clients, client)
				close(client.send)
			}
			s.mu.Unlock()
			log.Printf("Client disconnected. Total clients: %d", len(s.clients))

		case message := <-s.broadcast:
			s.mu.RLock()
			for client := range s.clients {
				// Check if client is subscribed to this symbol
				if s.shouldSendToClient(client, message) {
					select {
					case client.send <- s.marshalMessage(message):
					default:
						close(client.send)
						delete(s.clients, client)
					}
				}
			}
			s.mu.RUnlock()
		}
	}
}

func (s *WebSocketService) shouldSendToClient(client *Client, message *Message) bool {
	client.mu.RLock()
	defer client.mu.RUnlock()

	// If no subscriptions, send all messages
	if len(client.subscriptions) == 0 {
		return true
	}

	// Check if message contains subscribed symbols
	if data, ok := message.Data.(map[string]interface{}); ok {
		if symbol, ok := data["symbol"].(string); ok {
			return client.subscriptions[symbol]
		}
	}

	return false
}

func (s *WebSocketService) marshalMessage(message *Message) []byte {
	data, err := json.Marshal(message)
	if err != nil {
		log.Printf("Error marshaling message: %v", err)
		return []byte("{}")
	}
	return data
}

func (s *WebSocketService) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}

	client := &Client{
		conn:          conn,
		send:          make(chan []byte, 256),
		subscriptions: make(map[string]bool),
	}

	s.register <- client

	// Start goroutines for reading and writing
	go client.writePump()
	go client.readPump(s)
}

func (c *Client) readPump(service *WebSocketService) {
	defer func() {
		service.unregister <- c
		c.conn.Close()
	}()

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}

		// Parse client message
		var msg Message
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("Error parsing client message: %v", err)
			continue
		}

		// Handle client actions
		c.handleMessage(&msg, service)
	}
}

func (c *Client) writePump() {
	defer c.conn.Close()

	for message := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
			log.Printf("Write error: %v", err)
			return
		}
	}
}

func (c *Client) handleMessage(msg *Message, service *WebSocketService) {
	switch msg.Action {
	case "subscribe":
		c.mu.Lock()
		for _, symbol := range msg.Symbols {
			c.subscriptions[symbol] = true
			log.Printf("Client subscribed to %s", symbol)
		}
		c.mu.Unlock()

		// Send confirmation
		response := &Message{
			Action: "subscribed",
			Symbols: msg.Symbols,
		}
		data, _ := json.Marshal(response)
		c.send <- data

	case "unsubscribe":
		c.mu.Lock()
		for _, symbol := range msg.Symbols {
			delete(c.subscriptions, symbol)
			log.Printf("Client unsubscribed from %s", symbol)
		}
		c.mu.Unlock()

		// Send confirmation
		response := &Message{
			Action: "unsubscribed",
			Symbols: msg.Symbols,
		}
		data, _ := json.Marshal(response)
		c.send <- data

	case "ping":
		response := &Message{Action: "pong"}
		data, _ := json.Marshal(response)
		c.send <- data

	default:
		log.Printf("Unknown action: %s", msg.Action)
	}
}

func (s *WebSocketService) subscribeToRedis() {
	// Subscribe to all normalized data channels
	pubsub := s.redis.PSubscribe(s.ctx, "normalized:*")
	defer pubsub.Close()

	log.Println("Subscribed to Redis channels: normalized:*")

	for {
		msg, err := pubsub.ReceiveMessage(s.ctx)
		if err != nil {
			log.Printf("Redis subscription error: %v", err)
			continue
		}

		// Parse the normalized data
		var data map[string]interface{}
		if err := json.Unmarshal([]byte(msg.Payload), &data); err != nil {
			log.Printf("Error parsing Redis message: %v", err)
			continue
		}

		// Broadcast to WebSocket clients
		message := &Message{
			Action: "update",
			Data:   data,
		}

		select {
		case s.broadcast <- message:
		default:
			log.Println("Broadcast channel full, dropping message")
		}
	}
}

func (s *WebSocketService) handleHealth(w http.ResponseWriter, r *http.Request) {
	// Check Redis connection
	if err := s.redis.Ping(s.ctx).Err(); err != nil {
		http.Error(w, "Redis unhealthy", http.StatusServiceUnavailable)
		return
	}

	s.mu.RLock()
	clientCount := len(s.clients)
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "healthy",
		"clients": clientCount,
	})
}
