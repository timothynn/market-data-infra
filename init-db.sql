-- Market Data Infrastructure Database Schema

-- Create extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "timescaledb";

-- Data vendors table
CREATE TABLE vendors (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    name VARCHAR(100) NOT NULL UNIQUE,
    api_endpoint VARCHAR(255),
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Instruments/Securities table
CREATE TABLE instruments (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    symbol VARCHAR(20) NOT NULL,
    exchange VARCHAR(50),
    instrument_type VARCHAR(50), -- stock, option, future, forex, crypto
    name VARCHAR(255),
    currency VARCHAR(10),
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(symbol, exchange)
);

-- Market data table (hypertable for time-series optimization)
CREATE TABLE market_data (
    time TIMESTAMPTZ NOT NULL,
    instrument_id UUID NOT NULL,
    vendor_id UUID NOT NULL,
    open DECIMAL(20, 8),
    high DECIMAL(20, 8),
    low DECIMAL(20, 8),
    close DECIMAL(20, 8),
    volume BIGINT,
    vwap DECIMAL(20, 8),
    bid DECIMAL(20, 8),
    ask DECIMAL(20, 8),
    bid_size BIGINT,
    ask_size BIGINT,
    metadata JSONB,
    FOREIGN KEY (instrument_id) REFERENCES instruments(id),
    FOREIGN KEY (vendor_id) REFERENCES vendors(id)
);

-- Convert to hypertable for time-series optimization
SELECT create_hypertable('market_data', 'time');

-- Normalized market data view
CREATE TABLE normalized_market_data (
    time TIMESTAMPTZ NOT NULL,
    instrument_id UUID NOT NULL,
    open DECIMAL(20, 8),
    high DECIMAL(20, 8),
    low DECIMAL(20, 8),
    close DECIMAL(20, 8),
    volume BIGINT,
    vwap DECIMAL(20, 8),
    bid DECIMAL(20, 8),
    ask DECIMAL(20, 8),
    quality_score DECIMAL(3, 2), -- 0-1 score based on data quality
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (instrument_id) REFERENCES instruments(id)
);

SELECT create_hypertable('normalized_market_data', 'time');

-- Data quality logs
CREATE TABLE data_quality_logs (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    vendor_id UUID NOT NULL,
    instrument_id UUID NOT NULL,
    issue_type VARCHAR(100),
    severity VARCHAR(20), -- low, medium, high, critical
    description TEXT,
    detected_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (vendor_id) REFERENCES vendors(id),
    FOREIGN KEY (instrument_id) REFERENCES instruments(id)
);

-- API usage tracking
CREATE TABLE api_usage (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    client_id VARCHAR(100),
    endpoint VARCHAR(255),
    request_count INT DEFAULT 1,
    response_time_ms INT,
    status_code INT,
    timestamp TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP
);

SELECT create_hypertable('api_usage', 'timestamp');

-- Indexes for performance
CREATE INDEX idx_market_data_instrument ON market_data(instrument_id, time DESC);
CREATE INDEX idx_market_data_vendor ON market_data(vendor_id, time DESC);
CREATE INDEX idx_normalized_instrument ON normalized_market_data(instrument_id, time DESC);
CREATE INDEX idx_instruments_symbol ON instruments(symbol);
CREATE INDEX idx_data_quality_vendor ON data_quality_logs(vendor_id, detected_at DESC);
CREATE INDEX idx_api_usage_client ON api_usage(client_id, timestamp DESC);

-- Sample data vendors
INSERT INTO vendors (name, api_endpoint, is_active) VALUES
    ('Alpha Vantage', 'https://www.alphavantage.co/query', true),
    ('IEX Cloud', 'https://cloud.iexapis.com/stable', true),
    ('Polygon.io', 'https://api.polygon.io/v2', true),
    ('Binance', 'https://api.binance.com/api/v3', true);

-- Sample instruments
INSERT INTO instruments (symbol, exchange, instrument_type, name, currency) VALUES
    ('AAPL', 'NASDAQ', 'stock', 'Apple Inc.', 'USD'),
    ('GOOGL', 'NASDAQ', 'stock', 'Alphabet Inc.', 'USD'),
    ('BTCUSDT', 'BINANCE', 'crypto', 'Bitcoin/USDT', 'USD'),
    ('EURUSD', 'FOREX', 'forex', 'Euro/US Dollar', 'USD');
