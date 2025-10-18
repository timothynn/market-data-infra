{
  description = "Market Data Infrastructure - Cloud-native market data platform";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs {
          inherit system;
          config.allowUnfree = true;
        };

        # Script to build all services
        buildScript = pkgs.writeShellScriptBin "market-build" ''
          echo "🔨 Building Docker images..."
          ${pkgs.docker-compose}/bin/docker-compose build
        '';

        # Script to start services
        upScript = pkgs.writeShellScriptBin "market-up" ''
          echo "🚀 Starting services..."
          ${pkgs.docker-compose}/bin/docker-compose up -d
          echo "⏳ Waiting for services to be healthy..."
          sleep 10
          market-health
        '';

        # Script to stop services
        downScript = pkgs.writeShellScriptBin "market-down" ''
          echo "🛑 Stopping services..."
          ${pkgs.docker-compose}/bin/docker-compose down
        '';

        # Script to check health
        healthScript = pkgs.writeShellScriptBin "market-health" ''
          echo "🏥 Checking service health..."
          echo ""
          echo "=== API Gateway ==="
          ${pkgs.curl}/bin/curl -s http://localhost:8080/health | ${pkgs.jq}/bin/jq . || echo "❌ API Gateway not responding"
          
          echo ""
          echo "=== Database ==="
          ${pkgs.docker}/bin/docker exec market-data-db pg_isready -U admin && echo "✅ Database is healthy" || echo "❌ Database not responding"
          
          echo ""
          echo "=== Redis ==="
          ${pkgs.docker}/bin/docker exec market-data-cache redis-cli ping && echo "✅ Redis is healthy" || echo "❌ Redis not responding"
          
          echo ""
          echo "=== Prometheus ==="
          ${pkgs.curl}/bin/curl -s http://localhost:9090/-/healthy > /dev/null && echo "✅ Prometheus is healthy" || echo "❌ Prometheus not responding"
        '';

        # Script to view logs
        logsScript = pkgs.writeShellScriptBin "market-logs" ''
          ${pkgs.docker-compose}/bin/docker-compose logs -f "''${@}"
        '';

        # Script to restart services
        restartScript = pkgs.writeShellScriptBin "market-restart" ''
          echo "🔄 Restarting services..."
          ${pkgs.docker-compose}/bin/docker-compose restart "''${@}"
        '';

        # Script for quick start
        quickStartScript = pkgs.writeShellScriptBin "market-quick-start" ''
          echo "🚀 Quick Start: Building and starting all services..."
          market-build
          market-up
          echo ""
          echo "✅ Services started!"
          echo ""
          echo "📊 Access URLs:"
          echo "  API Gateway:    http://localhost:8080"
          echo "  WebSocket:      ws://localhost:8081/ws"
          echo "  Prometheus:     http://localhost:9090"
          echo "  Grafana:        http://localhost:3000 (admin/admin)"
          echo ""
          echo "📝 Useful commands:"
          echo "  market-logs       - View logs"
          echo "  market-health     - Check health"
          echo "  market-down       - Stop services"
          echo "  market-shell      - Enter development shell"
        '';

        # Script to backup database
        backupScript = pkgs.writeShellScriptBin "market-backup" ''
          echo "💾 Backing up database..."
          mkdir -p backups
          BACKUP_FILE="backups/backup_$(date +%Y%m%d_%H%M%S).sql"
          ${pkgs.docker}/bin/docker exec market-data-db pg_dump -U admin marketdata > "$BACKUP_FILE"
          echo "✅ Backup completed: $BACKUP_FILE"
        '';

        # Script to restore database
        restoreScript = pkgs.writeShellScriptBin "market-restore" ''
          if [ -z "$1" ]; then
            BACKUP_FILE=$(ls -t backups/*.sql | head -1)
            echo "📥 Restoring from latest backup: $BACKUP_FILE"
          else
            BACKUP_FILE="$1"
            echo "📥 Restoring from: $BACKUP_FILE"
          fi
          
          if [ ! -f "$BACKUP_FILE" ]; then
            echo "❌ Backup file not found: $BACKUP_FILE"
            exit 1
          fi
          
          cat "$BACKUP_FILE" | ${pkgs.docker}/bin/docker exec -i market-data-db psql -U admin marketdata
          echo "✅ Restore completed"
        '';

        # Script to clean everything
        cleanScript = pkgs.writeShellScriptBin "market-clean" ''
          echo "🧹 Cleaning up..."
          ${pkgs.docker-compose}/bin/docker-compose down -v
          ${pkgs.docker}/bin/docker system prune -f
          echo "✅ Cleanup completed"
        '';

        # Script to scale services
        scaleScript = pkgs.writeShellScriptBin "market-scale" ''
          echo "📈 Scaling services..."
          ${pkgs.docker-compose}/bin/docker-compose up -d --scale api-gateway=3 --scale ingestion-service=2
          echo "✅ Services scaled"
        '';

        # Script to open database shell
        dbShellScript = pkgs.writeShellScriptBin "market-db-shell" ''
          ${pkgs.docker}/bin/docker exec -it market-data-db psql -U admin -d marketdata
        '';

        # Script to open Redis shell
        redisShellScript = pkgs.writeShellScriptBin "market-redis-shell" ''
          ${pkgs.docker}/bin/docker exec -it market-data-cache redis-cli
        '';

        # Script to run tests
        testScript = pkgs.writeShellScriptBin "market-test" ''
          echo "🧪 Running tests..."
          for service in api-gateway ingestion normalization websocket; do
            if [ -d "services/$service" ]; then
              echo "Testing $service..."
              cd "services/$service" && ${pkgs.go}/bin/go test -v ./... && cd ../..
            fi
          done
        '';

        # Script to initialize project
        initScript = pkgs.writeShellScriptBin "market-init" ''
          echo "🎬 Initializing project..."
          mkdir -p services/{api-gateway,ingestion,normalization,websocket}
          mkdir -p backups logs k8s
          
          if [ ! -f .env ]; then
            if [ -f .env.template ]; then
              cp .env.template .env
              echo "✅ Created .env file from template"
              echo "⚠️  Please edit .env file and add your API keys!"
            else
              echo "⚠️  .env.template not found, skipping..."
            fi
          else
            echo "ℹ️  .env file already exists"
          fi
          
          echo "✅ Project initialized"
        '';

        # Script for load testing
        loadTestScript = pkgs.writeShellScriptBin "market-load-test" ''
          echo "🔥 Running load test..."
          if ! command -v ab &> /dev/null; then
            echo "❌ Apache Bench (ab) not found. Installing..."
            echo "Please run: nix-shell -p apacheHttpd"
            exit 1
          fi
          
          echo "Testing API endpoint..."
          ab -n 1000 -c 10 http://localhost:8080/api/v1/market-data/AAPL/latest
        '';

        # Script to show resource usage
        resourcesScript = pkgs.writeShellScriptBin "market-resources" ''
          echo "📊 Resource Usage:"
          ${pkgs.docker}/bin/docker stats --no-stream
        '';

        # Help script
        helpScript = pkgs.writeShellScriptBin "market-help" ''
          cat << 'EOF'
╔═══════════════════════════════════════════════════════════╗
║      Market Data Infrastructure - Command Reference       ║
╚═══════════════════════════════════════════════════════════╝

🚀 GETTING STARTED:
  market-init           - Initialize project structure
  market-quick-start    - Build and start everything
  market-shell          - Enter development shell

🔧 SERVICE MANAGEMENT:
  market-build          - Build all Docker images
  market-up             - Start all services
  market-down           - Stop all services
  market-restart [svc]  - Restart services (all or specific)
  market-scale          - Scale services horizontally
  market-health         - Check service health

📝 LOGS & MONITORING:
  market-logs [svc]     - View logs (all or specific service)
  market-resources      - Show resource usage

💾 DATABASE OPERATIONS:
  market-backup         - Backup database
  market-restore [file] - Restore database
  market-db-shell       - Open PostgreSQL shell
  market-redis-shell    - Open Redis CLI

🧪 TESTING:
  market-test           - Run all tests
  market-load-test      - Run load tests

🧹 MAINTENANCE:
  market-clean          - Remove containers and volumes

📚 DOCUMENTATION:
  View README.md for detailed documentation
  
🌐 SERVICE URLS:
  API Gateway:    http://localhost:8080
  WebSocket:      ws://localhost:8081/ws
  Prometheus:     http://localhost:9090
  Grafana:        http://localhost:3000 (admin/admin)

💡 EXAMPLES:
  market-logs api-gateway     - View API Gateway logs
  market-restart postgres     - Restart PostgreSQL only
  market-restore backups/backup_20251018.sql

EOF
        '';

      in
      {
        devShells.default = pkgs.mkShell {
          buildInputs = with pkgs; [
            # Core tools
            docker
            docker-compose
            gnumake
            
            # Development tools
            go
            gopls
            gotools
            go-tools
            
            # Database tools
            postgresql
            redis
            
            # Utilities
            curl
            jq
            git
            
            # Monitoring tools
            prometheus
            grafana
            
            # Optional utilities
            kubectl
            k9s
            
            # Custom scripts
            buildScript
            upScript
            downScript
            healthScript
            logsScript
            restartScript
            quickStartScript
            backupScript
            restoreScript
            cleanScript
            scaleScript
            dbShellScript
            redisShellScript
            testScript
            initScript
            loadTestScript
            resourcesScript
            helpScript
          ];

          shellHook = ''
            echo ""
            echo "╔═══════════════════════════════════════════════════════════╗"
            echo "║                                                           ║"
            echo "║   Welcome to Market Data Infrastructure Dev Shell        ║"
            echo "║                                                           ║"
            echo "╚═══════════════════════════════════════════════════════════╝"
            echo ""
            echo "🔧 Development environment loaded!"
            echo ""
            echo "📝 Quick commands:"
            echo "  market-help        - Show all available commands"
            echo "  market-quick-start - Build and start everything"
            echo "  market-health      - Check service status"
            echo ""
            echo "💡 First time? Run: market-init"
            echo ""
            
            # Set up aliases
            alias mup='market-up'
            alias mdown='market-down'
            alias mlogs='market-logs'
            alias mhealth='market-health'
            alias mbuild='market-build'
            alias mhelp='market-help'
            
            # Export environment variables
            export DOCKER_BUILDKIT=1
            export COMPOSE_DOCKER_CLI_BUILD=1
            
            # Create convenient function for docker-compose
            dc() {
              docker-compose "$@"
            }
          '';
        };

        # Package outputs for individual commands
        packages = {
          market-build = buildScript;
          market-up = upScript;
          market-down = downScript;
          market-health = healthScript;
          market-logs = logsScript;
          market-restart = restartScript;
          market-quick-start = quickStartScript;
          market-backup = backupScript;
          market-restore = restoreScript;
          market-clean = cleanScript;
          market-scale = scaleScript;
          market-db-shell = dbShellScript;
          market-redis-shell = redisShellScript;
          market-test = testScript;
          market-init = initScript;
          market-load-test = loadTestScript;
          market-resources = resourcesScript;
          market-help = helpScript;
        };

        # Default package
        packages.default = helpScript;

        # App definitions for 'nix run'
        apps = {
          default = {
            type = "app";
            program = "${helpScript}/bin/market-help";
          };
          build = {
            type = "app";
            program = "${buildScript}/bin/market-build";
          };
          up = {
            type = "app";
            program = "${upScript}/bin/market-up";
          };
          down = {
            type = "app";
            program = "${downScript}/bin/market-down";
          };
          health = {
            type = "app";
            program = "${healthScript}/bin/market-health";
          };
          quick-start = {
            type = "app";
            program = "${quickStartScript}/bin/market-quick-start";
          };
        };
      }
    );
}
