# 🚀 Nix Flake Setup Guide

This guide shows you how to use Nix Flakes to run the Market Data Infrastructure without needing to manually install Make, Docker Compose, Go, or any other dependencies.

## Prerequisites

### Install Nix (if not already installed)

#### Linux / macOS / WSL2:
```bash
curl --proto '=https' --tlsv1.2 -sSf -L https://install.determinate.systems/nix | sh -s -- install
```

Or using the official installer:
```bash
sh <(curl -L https://nixos.org/nix/install) --daemon
```

### Enable Flakes

Add to `~/.config/nix/nix.conf` (create if it doesn't exist):
```
experimental-features = nix-command flakes
```

Or set temporarily:
```bash
mkdir -p ~/.config/nix
echo "experimental-features = nix-command flakes" >> ~/.config/nix/nix.conf
```

## 🎯 Quick Start with Nix

### Method 1: Direct Commands (No Shell Entry)

Run commands directly without entering the shell:

```bash
# Show help
nix run .#default

# Quick start (build + start + check health)
nix run .#quick-start

# Start services
nix run .#up

# Check health
nix run .#health

# Stop services
nix run .#down
```

### Method 2: Development Shell (Recommended)

Enter the development shell with all tools available:

```bash
# Enter development shell
nix develop

# Now you have access to all commands:
market-help
market-quick-start
market-health
market-logs
```

### Method 3: Automatic with direnv (Best Experience)

Install direnv for automatic environment loading:

```bash
# Install direnv
nix-env -iA nixpkgs.direnv

# Hook into your shell (add to ~/.bashrc or ~/.zshrc)
eval "$(direnv hook bash)"  # for bash
eval "$(direnv hook zsh)"   # for zsh

# Allow direnv in this directory
direnv allow
```

Now every time you `cd` into the project directory, the environment loads automatically!

## 📋 Available Commands

Once in the nix shell (`nix develop`), you have access to:

### Service Management
```bash
market-build              # Build all Docker images
market-up                 # Start all services
market-down               # Stop all services
market-restart [service]  # Restart services
market-scale              # Scale services horizontally
market-health             # Check service health
```

### Logs & Monitoring
```bash
market-logs [service]     # View logs
market-resources          # Show resource usage
```

### Database Operations
```bash
market-backup             # Backup database
market-restore [file]     # Restore database
market-db-shell           # Open PostgreSQL shell
market-redis-shell        # Open Redis CLI
```

### Development
```bash
market-test               # Run tests
market-load-test          # Run load tests
market-init               # Initialize project structure
market-clean              # Clean up everything
```

### Help
```bash
market-help               # Show all commands
```

## 🎨 Shell Aliases

When in the nix shell, these shortcuts are available:

```bash
mup          # → market-up
mdown        # → market-down
mlogs        # → market-logs
mhealth      # → market-health
mbuild       # → market-build
mhelp        # → market-help
dc           # → docker-compose
```

## 📝 Complete Workflow Example

```bash
# 1. Clone repository
git clone <repository-url>
cd market-data-infrastructure

# 2. Enter nix shell
nix develop

# 3. Initialize project
market-init

# 4. Edit .env with your API keys
nano .env

# 5. Quick start everything
market-quick-start

# 6. Check that everything is running
market-health

# 7. View logs
market-logs

# 8. Test the API
curl http://localhost:8080/api/v1/instruments

# 9. When done, stop services
market-down
```

## 🔧 What's Included in the Nix Shell?

The development shell includes:

### Core Tools
- ✅ Docker & Docker Compose
- ✅ GNU Make
- ✅ Git

### Development Tools
- ✅ Go 1.21+ with language server
- ✅ Go tools (gofmt, goimports, etc.)

### Database Tools
- ✅ PostgreSQL client
- ✅ Redis CLI

### Utilities
- ✅ curl
- ✅ jq (JSON processor)

### Monitoring Tools
- ✅ Prometheus
- ✅ Grafana

### Kubernetes Tools (Optional)
- ✅ kubectl
- ✅ k9s (Kubernetes CLI)

### Custom Scripts
- ✅ All `market-*` commands

## 🚀 Running Without Entering Shell

You can run individual commands without entering the shell:

```bash
# Check health
nix run .#health

# View logs
nix run .#logs

# Start services
nix run .#up

# Stop services
nix run .#down
```

## 🐳 Docker Requirements

**Important**: Nix provides Docker and Docker Compose, but you still need Docker daemon running:

### Linux
```bash
# Start Docker daemon (usually already running)
sudo systemctl start docker
sudo systemctl enable docker

# Add your user to docker group (to avoid sudo)
sudo usermod -aG docker $USER
# Log out and back in for this to take effect
```

### macOS
Install Docker Desktop:
```bash
# Using Homebrew
brew install --cask docker
```

Then start Docker Desktop from Applications.

### Windows (WSL2)
Install Docker Desktop for Windows and enable WSL2 integration.

## 🎯 First-Time Setup

Complete first-time setup:

```bash
# 1. Enter nix shell
nix develop

# 2. Initialize project
market-init

# 3. Create .env from template
cp .env.template .env

# 4. Edit .env with your API keys
nano .env  # or use your preferred editor

# 5. Build everything
market-build

# 6. Start services
market-up

# 7. Wait for services to be ready (30 seconds)
sleep 30

# 8. Check health
market-health

# 9. Test API
curl http://localhost:8080/api/v1/instruments
```

## 🔄 Updating the Flake

To update all dependencies:

```bash
nix flake update
```

To update specific input:

```bash
nix flake lock --update-input nixpkgs
```

## 🐛 Troubleshooting

### "experimental-features" error
Add this to `~/.config/nix/nix.conf`:
```
experimental-features = nix-command flakes
```

### Docker daemon not running
```bash
# Check Docker status
docker ps

# Start Docker
sudo systemctl start docker  # Linux
# or open Docker Desktop      # macOS/Windows
```

### Permission denied (Docker)
```bash
# Add user to docker group
sudo usermod -aG docker $USER

# Log out and back in, or run:
newgrp docker
```

### Nix shell is slow to load
First load downloads and builds everything. Subsequent loads are instant due to caching.

### Command not found in shell
Make sure you're in the nix shell:
```bash
nix develop
```

## 🎨 Customizing the Shell

Edit `flake.nix` to add more tools:

```nix
buildInputs = with pkgs; [
  # Add your tools here
  htop
  neovim
  # etc...
];
```

## 📚 Additional Resources

- **Nix Flakes**: https://nixos.wiki/wiki/Flakes
- **Nix Manual**: https://nixos.org/manual/nix/stable/
- **direnv**: https://direnv.net/
- **Nix Pills**: https://nixos.org/guides/nix-pills/

## ⚡ Performance Tips

1. **Use direnv**: Automatically loads environment when entering directory
2. **Use nix run for one-off commands**: Faster than entering shell
3. **Keep nix store clean**: Run `nix-collect-garbage -d` periodically

## 🎉 Benefits of Using Nix

✅ **Reproducible**: Same environment on every machine  
✅ **Isolated**: Doesn't interfere with system packages  
✅ **Declarative**: Everything defined in `flake.nix`  
✅ **Versioned**: Pin exact versions of all dependencies  
✅ **Fast**: Cached builds, instant subsequent loads  
✅ **Clean**: Easy cleanup with `nix-collect-garbage`  

## 💡 Pro Tips

1. **Use direnv** for automatic environment loading
2. **Create aliases** in your shell config:
   ```bash
   alias market='nix develop --command market-help'
   ```
3. **Pin nixpkgs** for reproducibility:
   ```bash
   nix flake lock --update-input nixpkgs
   ```
4. **Share environments** by committing `flake.lock`

---

**Happy coding! 🚀**

If you encounter any issues, please open an issue on GitHub or check the main README.md for more information.
