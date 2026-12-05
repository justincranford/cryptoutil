# Development Environment Setup

This guide covers setting up a complete development environment for the cryptoutil project on Windows, Linux, and macOS systems.

## Document Map

| Section | Purpose |
|---------|---------|
| [Prerequisites Overview](#prerequisites-overview) | Supported tool versions and the tools required for development. |
| [Why Each Tool is Required](#why-each-tool-is-required) | Rationale for the Go, container, testing, and security toolchain. |
| [Platform-Specific Setup](#platform-specific-setup) | Installation and configuration steps for Windows, Linux, and macOS. |
| [Common Setup Steps](#common-setup-steps) | Repository setup, module initialization, code generation, builds, and hooks. |
| [IDE Configuration](#ide-configuration) | VS Code configuration, optional Windows Go cache/temp paths, and editor troubleshooting. |
| [Project Setup](#project-setup) | Running the services with SQLite or PostgreSQL and using live reload. |
| [Verification](#verification) | Version checks and project-wide verification commands. |
| [Troubleshooting](#troubleshooting) | Common development environment problems and help resources. |
| [Gatling Load Tests (Optional)](#gatling-load-tests-optional) | Prerequisites and commands for load testing. |
| [Security Testing (Optional)](#security-testing-optional) | Manual DAST and container image scanning. |
| [Architecture References](#architecture-references) | Links to the canonical engineering handbook sections. |

## Table of Contents

- [Document Map](#document-map)
- [Prerequisites Overview](#prerequisites-overview)
  - [Minimum Version Requirements](#minimum-version-requirements)
  - [Go Development Tools](#go-development-tools)
  - [Security & Testing Tools](#security--testing-tools)
  - [Node.js Tools](#nodejs-tools)
  - [Python Tools](#python-tools)
- [Why Each Tool is Required](#why-each-tool-is-required)
  - [Core Development (Go 1.27.4+)](#core-development-go-1274)
  - [Docker & Docker Compose](#docker--docker-compose)
  - [Python 3.14+ (3.15.0 latest stable)](#python-314-3150-latest-stable)
  - [Node.js 24.22.0+ LTS](#nodejs-24220-lts)
  - [Java 21 LTS (Optional - Load Testing Only)](#java-21-lts-optional---load-testing-only)
  - [golangci-lint v2.14.0+](#golangci-lint-v2140)
  - [Gremlins (Mutation Testing)](#gremlins-mutation-testing)
  - [Security Tools (Trivy, Nuclei)](#security-tools-trivy-nuclei)
- [Platform-Specific Setup](#platform-specific-setup)
  - [Windows](#windows)
    - [1. Install Core Prerequisites](#1-install-core-prerequisites)
    - [2. Install Go Development Tools](#2-install-go-development-tools)
    - [3. Install Node.js Tools](#3-install-nodejs-tools)
    - [4. Install Python Tools](#4-install-python-tools)
    - [5. Install Security & Testing Tools](#5-install-security--testing-tools)
    - [6. Configure PowerShell Execution Policy](#6-configure-powershell-execution-policy)
    - [7. Configure Go Build and Temporary Directories (Optional)](#7-configure-go-build-and-temporary-directories-optional)
  - [Linux](#linux)
    - [1. Install Core Prerequisites](#1-install-core-prerequisites-1)
    - [2. Install Go Development Tools](#2-install-go-development-tools-1)
    - [3. Install Node.js Tools](#3-install-nodejs-tools-1)
    - [4. Install Python Tools](#4-install-python-tools-1)
    - [5. Install Security & Testing Tools](#5-install-security--testing-tools-1)
  - [macOS](#macos)
    - [1. Install Core Prerequisites](#1-install-core-prerequisites-2)
    - [2. Install Go Development Tools](#2-install-go-development-tools-2)
    - [3. Install Node.js & Python Tools](#3-install-nodejs--python-tools)
    - [4. Install Security & Testing Tools](#4-install-security--testing-tools)
- [Common Setup Steps](#common-setup-steps)
  - [1. Clone the Repository](#1-clone-the-repository)
  - [2. Configure Git Line Endings (not required for this repo)](#2-configure-git-line-endings-not-required-for-this-repo)
  - [3. Initialize Go Modules](#3-initialize-go-modules)
  - [4. Install Pre-commit Hooks](#4-install-pre-commit-hooks)
  - [5. Generate OpenAPI Code](#5-generate-openapi-code)
  - [6. Build and Test](#6-build-and-test)
  - [7. Verify Pre-commit Hooks](#7-verify-pre-commit-hooks)
- [IDE Configuration](#ide-configuration)
  - [VS Code Setup](#vs-code-setup)
    - [Optional: Windows Go Build and Temporary Directories](#optional-windows-go-build-and-temporary-directories)
  - [Troubleshooting VS Code](#troubleshooting-vs-code)
- [Project Setup](#project-setup)
  - [Development with SQLite (Recommended)](#development-with-sqlite-recommended)
  - [Development with PostgreSQL](#development-with-postgresql)
  - [Live Reload with air (Recommended for Active Development)](#live-reload-with-air-recommended-for-active-development)
  - [Access the Application](#access-the-application)
- [Verification](#verification)
  - [Run Full Verification](#run-full-verification)
- [Troubleshooting](#troubleshooting)
  - [Common Issues](#common-issues)
  - [Getting Help](#getting-help)
- [Gatling Load Tests (Optional)](#gatling-load-tests-optional)
  - [Prerequisites](#prerequisites)
  - [Running Load Tests](#running-load-tests)
  - [JDK Configuration for Gatling](#jdk-configuration-for-gatling)
- [Security Testing (Optional)](#security-testing-optional)
  - [Manual Nuclei Scanning](#manual-nuclei-scanning)
  - [Container Vulnerability Scanning](#container-vulnerability-scanning)
- [Architecture References](#architecture-references)

---

## Prerequisites Overview

### Minimum Version Requirements

Current releases below are checked as of 2026-10-15. Docker, Python, and Maven do not publish LTS
tracks. Python 3.14 remains the supported project floor; 3.15 is the latest stable release, not a
new support claim.

| Tool | Minimum / Project Pin | Current recommendation | Purpose | Required For |
|------|-----------------------|------------------------|---------|--------------|
| **Go** | 1.27.4+ | 1.27.4 (project pin) | Primary language | All development |
| **Docker** | 29.8.2+ Engine | 29.8.2 Engine / Desktop 4.95.0 | Containerization | PostgreSQL, E2E tests, deployments |
| **Docker Compose** | v5.6.0+ | v5.6.0 | Container orchestration | Multi-service deployments, recursive includes |
| **Python** | 3.14+ | 3.15.0 (latest stable; no LTS) | Pre-commit hooks, utilities | Code quality automation |
| **Node.js** | 24.22.0+ LTS | v24.22.0 (Node 24 LTS) | Spell checking, markdown linting | Pre-commit hooks |
| **Java** | 21 LTS | 21 (project pin; Java 25 is newer LTS) | Gatling load tests | Performance testing (optional) |
| **Maven** | 3.10.0+ | 3.10.0 (latest stable; no LTS) | Java build tool | Gatling tests (optional) |
| **Git** | 2.40+ | Current stable | Version control | All development |

See [ENG-HANDBOOK.md Section 2.2 Architecture Strategy](ENG-HANDBOOK.md#22-architecture-strategy) for version consistency requirements — all tools MUST use the same version across development, CI/CD, Docker, and documentation.

### Go Development Tools

| Tool | Installation | Purpose |
|------|-------------|---------|
| **golangci-lint** | `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0` | Comprehensive linting (includes 50+ linters) |
| **gofumpt** | `go install mvdan.cc/gofumpt@latest` | Strict Go formatting (gofmt superset) |
| **goimports** | `go install golang.org/x/tools/cmd/goimports@latest` | Auto-import organization |
| **gopls** | `go install golang.org/x/tools/gopls@latest` | Go language server for VS Code |
| **staticcheck** | `go install honnef.co/go/tools/cmd/staticcheck@latest` | Advanced static analysis |
| **govulncheck** | `go install golang.org/x/vuln/cmd/govulncheck@v1.9.0` | Go vulnerability scanning |
| **gremlins** | `go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0` | Mutation testing |
| **oapi-codegen** | `go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest` | OpenAPI code generation |
| **air** | `go install github.com/air-verse/air@latest` | Live reload for development (hot-rebuild on Save) |

### Security & Testing Tools

| Tool | Installation | Purpose |
|------|-------------|---------|
| **Trivy** | Platform-specific | Container vulnerability scanning |
| **Nuclei** | Platform-specific | Dynamic security scanning (DAST) |
| **act** | Platform-specific | Local GitHub Actions testing |

### Node.js Tools

| Tool | Installation | Purpose |
|------|-------------|---------|
| **cspell** | `npm install -g cspell` | Spell checking in code/docs |
| **markdownlint-cli2** | `npm install -g markdownlint-cli2` | Markdown linting with auto-fix |

### Python Tools

| Tool | Installation | Purpose |
|------|-------------|---------|
| **pre-commit** | `uvx pre-commit install` | Git hooks framework |
| **pytest** | `uvx pytest` | Python testing (if writing Python) |

---

## Why Each Tool is Required

### Core Development (Go 1.27.4+)

**Why this version?** Go 1.27.4 includes the certificate-validation fix from Go 1.27.3 and the
subsequent GO-2026-6859 security fix. CI and container builds use the same release.

**Core project dependencies built and tested with this toolchain:**

```text
github.com/gofiber/fiber/v2       # HTTP framework
gorm.io/gorm                       # ORM for PostgreSQL/SQLite
modernc.org/sqlite                 # CGO-free SQLite driver
go.opentelemetry.io/otel          # Observability (traces, metrics, logs)
github.com/go-jose/go-jose/v4     # JOSE (JWK, JWS, JWE) operations
github.com/testcontainers/testcontainers-go  # Integration testing
```

### Docker & Docker Compose

**Why required?**

- **PostgreSQL**: Primary production database runs in containers
- **E2E Tests**: Integration tests use testcontainers-go
- **Observability Stack**: OpenTelemetry Collector, Grafana LGTM in containers
- **CI/CD Parity**: Local testing matches GitHub Actions environment

See [ENG-HANDBOOK.md Section 12 Deployment Architecture](ENG-HANDBOOK.md#12-deployment-architecture) for Docker Compose conventions and [Section 9.4.2](ENG-HANDBOOK.md#942-docker-desktop-and-testcontainers-api-compatibility) for testcontainers API compatibility requirements.

### Python 3.14+ (3.15.0 latest stable)

**Why required?**

- **pre-commit hooks**: Framework for automated code quality checks
- **Custom CICD tools**: Some utility scripts use Python
- **Type hints**: Python 3.14+ is the supported project floor; Python 3.15.0 is the latest stable release

### Node.js 24.22.0+ LTS

**Why required?**

- **cspell**: Catches spelling errors in code comments and documentation
- **markdownlint-cli2**: Enforces consistent markdown formatting

### Java 21 LTS (Optional - Load Testing Only)

**Why required?**

- **Gatling**: Industry-standard load testing tool (Scala/Java-based)
- **Maven**: Build tool for Gatling test projects
- **Location**: `test/load/` directory

**Skip if:** Not running performance/load tests.

### golangci-lint v2.14.0+

**Why this specific tool and version?**

- Runs 50+ linters in a single pass (efficient CI/CD)
- Built-in gofumpt and goimports with `--fix` flag
- v2.x has breaking config changes from v1.x (see `.golangci.yml`)
- Pre-commit hooks depend on this version

See [ENG-HANDBOOK.md Section 11.3 Code Quality Standards](ENG-HANDBOOK.md#113-code-quality-standards) for linter configuration, required linters, and enforcement rules.

**VS Code Go extension**: Set `go.lintTool` to `golangci-lint-v2`, as configured in
[workspace settings](../.vscode/settings.json). The `golangci-lint` selector installs the legacy
v1 module, even when it requests `@latest`; it does not select the v2 module automatically.
Map `go.alternateTools`'s `golangci-lint-v2` entry to `golangci-lint`, the binary name installed by v2.
After changing the selector, install v2 using the pinned command above and verify
`golangci-lint --version`. Keep lint-on-save disabled to avoid concurrent repository-wide lint runs.

### Gremlins (Mutation Testing)

**Why required?**

- Validates test quality by introducing code mutations
- Ensures tests actually catch bugs (not just coverage theater)
- CI/CD workflow `ci-mutation.yml` requires this tool

See [ENG-HANDBOOK.md Section 10.5 Mutation Testing Strategy](ENG-HANDBOOK.md#105-mutation-testing-strategy) for mutation targets (≥95% production, ≥98% infrastructure) and exemptions.

### Security Tools (Trivy, Nuclei)

**Why required?**

- **Trivy**: Scans container images for CVEs before deployment
- **Nuclei**: Dynamic security testing (DAST) for API endpoints
- Used by CI/CD workflows `ci-sast.yml` and `ci-dast.yml`

See [ENG-HANDBOOK.md Section 6.2 SDLC Security Strategy](ENG-HANDBOOK.md#62-sdlc-security-strategy) for security scanning requirements and [Section 10.11 DAST Strategy](ENG-HANDBOOK.md#1011-dast-strategy) for dynamic testing patterns.

---

## Platform-Specific Setup

### Windows

#### 1. Install Core Prerequisites

**Go 1.27.4+**

```powershell
# Download and install from https://golang.org/dl/
# Or use winget:
winget install --id Google.Go --source winget

# Verify installation
go version
# Expected: go version go1.27.4 windows/amd64
```

**Docker Desktop**

```powershell
# Download and install from https://www.docker.com/products/docker-desktop
# Or use winget:
winget install --id Docker.DockerDesktop --source winget

# Verify installation
docker --version
docker compose version
```

**Python 3.15.0 (3.14+ remains the project minimum)**

```powershell
# Download and install the latest stable release from https://python.org/downloads/
# Python 3.14+ is the supported minimum; 3.15.0 is current stable.

# Verify installation (may need to restart terminal)
python --version
# Expected: Python 3.15.x (3.14+ satisfies the project minimum)

# Install uv (Python package runner)
# Option 1: winget
winget install --id astral-sh.uv --source winget
# Option 2: curl
powershell -ExecutionPolicy ByPass -c "irm https://astral.sh/uv/install.ps1 | iex"
uv --version
```

**Node.js 24.22.0+ LTS**

```powershell
# Option 1: Download from https://nodejs.org/
# Option 2: Use winget
winget install --id OpenJS.NodeJS.LTS --source winget

# Option 3: Use nvm-windows for version management
# Download nvm-windows from: https://github.com/coreybutler/nvm-windows/releases
nvm install 24.22.0
nvm use 24.22.0

# Verify installation
node --version
npm --version
```

**Java 21 LTS (Optional - For Gatling Load Tests)**

```powershell
# Download from https://adoptium.net/temurin/releases/?version=21
# Or use winget:
winget install --id EclipseAdoptium.Temurin.21.JDK --source winget

# Set JAVA_HOME environment variable
[System.Environment]::SetEnvironmentVariable("JAVA_HOME", "C:\Program Files\Eclipse Adoptium\jdk-21.0.x.x-hotspot", "User")

# Verify installation (restart terminal)
java -version
# Expected: openjdk version "21.0.x"
```

**Maven 3.10.0+ (Optional - For Gatling Load Tests)**

```powershell
# Download from https://maven.apache.org/download.cgi
# Or use winget:
winget install --id Apache.Maven --source winget

# Or use the Maven Wrapper included in test/load/ (recommended)
cd test\load
.\mvnw --version
```

**Git**

```powershell
# Usually pre-installed, otherwise:
winget install --id Git.Git --source winget

# Verify
git --version
```

#### 2. Install Go Development Tools

```powershell
# Install golangci-lint (comprehensive linting)
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0

# Install gofumpt (strict Go formatting)
go install mvdan.cc/gofumpt@latest

# Install goimports (import organization)
go install golang.org/x/tools/cmd/goimports@latest

# Install gopls (Go language server)
go install golang.org/x/tools/gopls@latest

# Install staticcheck (advanced static analysis)
go install honnef.co/go/tools/cmd/staticcheck@latest

# Install govulncheck (vulnerability scanning)
go install golang.org/x/vuln/cmd/govulncheck@v1.9.0

# Install gremlins (mutation testing)
go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0

# Install oapi-codegen (OpenAPI code generation)
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest

# Verify all tools
golangci-lint --version
gofumpt --version
gopls version
staticcheck --version
govulncheck --version
gremlins --version
```

#### 3. Install Node.js Tools

```powershell
# Install cspell (spell checking)
npm install -g cspell

# Install markdownlint-cli2 (markdown linting)
npm install -g markdownlint-cli2

# Verify
cspell --version
markdownlint-cli2 --version
```

#### 4. Install Python Tools

```powershell
# Install pre-commit hooks
uvx pre-commit install

# Verify
uvx pre-commit --version
```

#### 5. Install Security & Testing Tools

```powershell
# Install Trivy (container vulnerability scanning)
# Download from: https://github.com/aquasecurity/trivy/releases
# Extract and add to PATH

# Install Nuclei (DAST scanning)
# Download from: https://github.com/projectdiscovery/nuclei/releases
# Extract and add to PATH

# Install act (local GitHub Actions testing)
# Download from: https://github.com/nektos/act/releases
# Extract and add to PATH

# Verify
trivy --version
nuclei --version
act --version
```

#### 6. Configure PowerShell Execution Policy

**Important Security Requirement:** PowerShell's default execution policy prevents scripts from running.

```powershell
# Check current policy
Get-ExecutionPolicy -List

# Set policy to allow local scripts (recommended for development)
Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned -Force

# Verify
Get-ExecutionPolicy -Scope CurrentUser
# Expected: RemoteSigned
```

#### 7. Configure Go Build and Temporary Directories (Optional)

For VS Code, configure per-user Go environment overrides in User `settings.json` instead of
setting global Windows environment variables. See [VS Code Setup](#vs-code-setup) for an example.

---

### Linux

#### 1. Install Core Prerequisites

**Ubuntu/Debian:**

```bash
# Update package list
sudo apt update

# Install Go 1.27.4+
wget https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.4.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin:$(go env GOPATH)/bin' >> ~/.bashrc
source ~/.bashrc

# Verify
go version

# Install Docker Engine 29.8.2+ and Compose v5.6.0+ using Docker's official repository:
# https://docs.docker.com/engine/install/ubuntu/
sudo systemctl start docker
sudo systemctl enable docker
sudo usermod -aG docker $USER

# Verify (logout/login required for group membership)
docker --version
docker compose version

# Install distribution Python (3.14+ minimum; 3.15.0 latest stable)
sudo apt install -y python3 python3-venv

# Install uv (Python package runner)
curl -LsSf https://astral.sh/uv/install.sh | sh

# Verify
python3 --version

# Install Node.js 24.x LTS
curl -fsSL https://deb.nodesource.com/setup_24.x | sudo -E bash -
sudo apt install -y nodejs

# Verify
node --version
npm --version

# Install Git
sudo apt install -y git

# Verify
git --version
```

**Java 21 LTS (Optional - For Gatling Load Tests)**

```bash
# Install Java 21
sudo apt install -y openjdk-21-jdk

# Set JAVA_HOME
echo 'export JAVA_HOME=/usr/lib/jvm/java-21-openjdk-amd64' >> ~/.bashrc
source ~/.bashrc

# Verify
java -version

# Maven is included via Maven Wrapper in test/load/
# Or install globally:
sudo apt install -y maven
```

**Fedora/RHEL/CentOS:**

```bash
# Install Go
wget https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf go1.27.4.linux-amd64.tar.gz
echo 'export PATH=$PATH:/usr/local/go/bin:$(go env GOPATH)/bin' >> ~/.bashrc
source ~/.bashrc

# Install Docker Engine 29.8.2+ and Compose v5.6.0+ using Docker's official repository:
# https://docs.docker.com/engine/install/fedora/
sudo systemctl start docker
sudo systemctl enable docker
sudo usermod -aG docker $USER

# Install distribution Python (3.14+ minimum; 3.15.0 latest stable)
sudo dnf install -y python3

# Install uv (Python package runner)
curl -LsSf https://astral.sh/uv/install.sh | sh

# Install Node.js
curl -fsSL https://rpm.nodesource.com/setup_24.x | sudo bash -
sudo dnf install -y nodejs

# Install Git
sudo dnf install -y git

# Install Java 21 (optional)
sudo dnf install -y java-21-openjdk-devel
```

#### 2. Install Go Development Tools

```bash
# Install all Go tools
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
go install mvdan.cc/gofumpt@latest
go install golang.org/x/tools/cmd/goimports@latest
go install golang.org/x/tools/gopls@latest
go install honnef.co/go/tools/cmd/staticcheck@latest
go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest

# Verify
golangci-lint --version
```

#### 3. Install Node.js Tools

```bash
npm install -g cspell markdownlint-cli2
```

#### 4. Install Python Tools

```bash
uvx pre-commit install
```

#### 5. Install Security & Testing Tools

```bash
# Install Trivy
sudo apt install -y wget apt-transport-https gnupg lsb-release
wget -qO - https://aquasecurity.github.io/trivy-repo/deb/public.key | sudo apt-key add -
echo "deb https://aquasecurity.github.io/trivy-repo/deb $(lsb_release -sc) main" | sudo tee /etc/apt/sources.list.d/trivy.list
sudo apt update
sudo apt install -y trivy

# Install Nuclei
go install github.com/projectdiscovery/nuclei/v3/cmd/nuclei@latest

# Install act (local GitHub Actions)
curl -s https://raw.githubusercontent.com/nektos/act/master/install.sh | sudo bash
```

---

### macOS

#### 1. Install Core Prerequisites

```bash
# Install Homebrew if not already installed
/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"

# Install Go 1.27.4+
brew install go

# Install Docker Desktop
brew install --cask docker

# Install the latest stable Python (3.14+ remains the supported project floor)
brew install python

# Install uv (Python package runner)
brew install uv

# Install Node.js 24.x LTS
brew install node@24

# Install Git
brew install git

# Install Java 21 (optional - for Gatling)
brew install openjdk@21
sudo ln -sfn /opt/homebrew/opt/openjdk@21/libexec/openjdk.jdk /Library/Java/JavaVirtualMachines/openjdk-21.jdk

# Verify all
go version
docker --version
python3 --version
node --version
git --version
java -version  # if installed
```

#### 2. Install Go Development Tools

```bash
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
go install mvdan.cc/gofumpt@latest
go install golang.org/x/tools/cmd/goimports@latest
go install golang.org/x/tools/gopls@latest
go install honnef.co/go/tools/cmd/staticcheck@latest
go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.6.0
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@latest
```

#### 3. Install Node.js & Python Tools

```bash
npm install -g cspell markdownlint-cli2
uvx pre-commit install
```

#### 4. Install Security & Testing Tools

```bash
brew install trivy nuclei act
```

---

## Common Setup Steps

### 1. Clone the Repository

```bash
git clone https://github.com/justincranford/cryptoutil.git
cd cryptoutil
```

### 2. Configure Git Line Endings (not required for this repo)

This repo uses `.gitattributes * text=auto eol=lf` — the `eol=lf` attribute overrides
`core.autocrlf` for all text files. Windows developers get LF checkouts automatically.
No `core.autocrlf` configuration is required.

**Local git config** (verify with `git config list --local`):
```
core.autocrlf=input          # Convert CRLF→LF on commit, no conversion on checkout
core.safecrlf=false          # Allow .gitattributes to handle all line-ending logic
```

These settings (already set) ensure `.gitattributes` has full control without interference.

> **Why LF everywhere?** gofumpt, gofmt, and goimports always output LF regardless of
> platform. YAML, Markdown, SQL, and other text tooling also default to LF. CI/CD runs on
> Linux. LF-everywhere eliminates the CRLF/LF working-tree dirty-state issues that occur
> when `core.autocrlf=true` and a formatter rewrites files with LF.
>
> **If `git status` ever shows a large dirty tree** after running `golangci-lint --fix`,
> verify the assigned worktree and inspect staged, unstaged, and untracked paths first.
> Re-normalize only a reviewed file that is explicitly assigned and owned:
>
> ```bash
> git add --renormalize -- path/to/reviewed-owned-file
> ```
>
> Do not use `.` or stage inherited/other-owner changes.

### 3. Initialize Go Modules

```bash
go mod tidy
go mod download
```

### 4. Install Pre-commit Hooks

```bash
pre-commit install
pre-commit install --hook-type commit-msg
pre-commit install --hook-type pre-push
```

### 5. Generate OpenAPI Code

```bash
go generate ./...
```

### 6. Build and Test

```bash
# Build all packages
go build ./...

# Run tests
go test ./... -cover

# Run linting
golangci-lint run --timeout=10m
```

### 7. Verify Pre-commit Hooks

```bash
# Run all hooks on all files
pre-commit run --all-files
```

---

## IDE Configuration

### VS Code Setup

1. **Install VS Code**: Download from <https://code.visualstudio.com/>

2. **Install Go Extension**: Search "Go" by Google in Extensions

3. **gopls Configuration**: The project includes optimized `.vscode/settings.json`:

```json
{
  "go.useLanguageServer": true,
  "go.formatOnSave": true,
  "gopls": {
    "formatting.gofumpt": true,
    "ui.inlayhint.hints": {
      "assignVariableTypes": true,
      "parameterNames": true,
      "rangeVariableTypes": true
    }
  }
}
```

#### Optional: Windows Go Build and Temporary Directories

To use stable OS defaults for Go builds outside VS Code, set the following persistent Windows
**User** environment variables from **Edit environment variables for your account**:

| Variable | Value |
|----------|-------|
| `GOCACHE` | `R:\Go\GOCACHE` |
| `GOTMPDIR` | `R:\Go\GOTMP` |

Do not change the Windows `TMP` or `TEMP` defaults at User or System scope for this setup. The
VS Code-specific `TMP` and `TEMP` values below may point to a different directory. The example
uses `R:`; replace it with a drive and paths available on your machine. The drive can be a RAM
drive or a regular disk. Go creates the build cache on demand, but custom `GOTMPDIR`, `TMP`, and
`TEMP` directories must already exist. For a RAM drive that resets on reboot, a VS Code workspace
task can recreate them when the folder opens.

After changing persistent Windows User variables, fully restart VS Code and any existing shells or
tool processes so they inherit the new values.

```jsonc
{
    // "go.toolsGopath": "R:/Go",
    // "go.alternateTools": { "gopls": "R:/Go/BIN/gopls.exe" },
    "go.toolsEnvVars": {
        // "GOPATH": "R:/Go",
        // "GOBIN": "R:/Go/BIN",
        // "GOMODCACHE": "R:/Go/MOD_CACHE",
        // "GOENV": "R:/Go/CONFIG/go.env",
        "GOCACHE": "R:/Go/GOCACHE",
        "GOTMPDIR": "R:/Go/GOTMP",
        "TMP": "R:/Go/OSTMP",
        "TEMP": "R:/Go/OSTMP"
    },
    "go.testEnvVars": {
        // "GOPATH": "R:/Go",
        // "GOBIN": "R:/Go/BIN",
        // "GOMODCACHE": "R:/Go/MOD_CACHE",
        // "GOENV": "R:/Go/CONFIG/go.env",
        "GOCACHE": "R:/Go/GOCACHE",
        "GOTMPDIR": "R:/Go/GOTMP",
        "TMP": "R:/Go/OSTMP",
        "TEMP": "R:/Go/OSTMP"
    },
    "terminal.integrated.env.windows": {
        // "GOPATH": "R:/Go",
        // "GOBIN": "R:/Go/BIN",
        // "GOMODCACHE": "R:/Go/MOD_CACHE",
        // "GOENV": "R:/Go/CONFIG/go.env",
        "GOCACHE": "R:/Go/GOCACHE",
        "GOTMPDIR": "R:/Go/GOTMP",
        "TMP": "R:/Go/OSTMP",
        "TEMP": "R:/Go/OSTMP"
    }
}
```

For example, add this task to `.vscode/tasks.json`, using the same paths configured above:

```json
{
    "version": "2.0.0",
    "tasks": [
        {
            "label": "Create Go RAM-disk directories",
            "type": "process",
            "command": "powershell.exe",
            "args": [
                "-NoProfile",
                "-NonInteractive",
                "-Command",
                "New-Item -ItemType Directory -Force -Path 'R:\\Go\\GOCACHE','R:\\Go\\GOTMP','R:\\Go\\OSTMP' | Out-Null"
            ],
            "runOptions": {
                "runOn": "folderOpen"
            },
            "problemMatcher": []
        }
    ]
}
```

VS Code may require workspace trust before running a folder-open task. Keep RAM-disk-specific
`tasks.json` files local rather than committing personal drive paths to the repository.

`go.toolsEnvVars` applies to Go tools launched by the Go extension, `go.testEnvVars` applies to
tests launched through the extension, and `terminal.integrated.env.windows` applies to processes
started in VS Code's integrated terminals. `TMP` and `TEMP` affect general temporary-file handling
for those processes, so both point to the same directory. These settings do not remove Windows
User or Machine environment variables: a `GOMODCACHE` inherited from Windows remains active even
when its VS Code setting is commented out. Check the effective value with `go env GOMODCACHE`.
To remove a stale User-level override, run
`[Environment]::SetEnvironmentVariable("GOMODCACHE", $null, "User")` in PowerShell, then fully
restart VS Code. Apply the same approach to other stale Go variables as needed.

`GOCACHE` stores Go build-cache data and `GOTMPDIR` holds temporary Go build files. These settings
do not automatically place every executable produced by `go build` in these directories; use
`go build -o <path>` to choose the final executable's location.

On another machine, use a drive and paths that exist there, or remove the overrides to use Go and
Windows defaults. A RAM drive loses its contents when reset, so Go may need to recreate temporary
files and rebuild cached artifacts. Keep endpoint protection enabled. Only consider an exception
for a confirmed scanner conflict, with device-owner or administrator approval; scope it to the
generated test artifacts and restore it after verification.

### Troubleshooting VS Code

```bash
# If gopls not found, add to PATH
export PATH=$PATH:$(go env GOPATH)/bin

# Clear gopls cache if slow
rm -rf $(go env GOPATH)/pkg/mod/cache/gopls

# Restart language server in VS Code
# Ctrl+Shift+P → "Go: Restart Language Server"
```

---

## Project Setup

### Development with SQLite (Recommended)

```bash
# SQLite uses in-memory database - no setup required
go run ./cmd/cryptoutil/main.go --dev
```

See [ENG-HANDBOOK.md Section 7 Data Architecture](ENG-HANDBOOK.md#7-data-architecture) for the 3-tier database strategy (SQLite in unit/integration tests; PostgreSQL only in E2E) and cross-database compatibility patterns.

### Development with PostgreSQL

```bash
# Start shared-postgres with Docker Compose (compose includes shared-postgres automatically)
cd deployments/sm-kms
docker compose --profile postgres up -d

# Direct database access (no host port exposure — use docker exec)
docker exec postgres-leader psql -U sm_kms_user -d sm_kms_database

# Run with PostgreSQL config
go run ./cmd/cryptoutil/main.go --config=configs/dev/postgresql.yml
```

### Live Reload with air (Recommended for Active Development)

Install air once:

```bash
go install github.com/air-verse/air@latest
```

Run a service with live reload — air rebuilds and restarts on every `.go` file save:

```bash
# Syntax: SERVICE=<service-name> air
# SERVICE must match a directory under cmd/

# SM Key Management Service (key management, messaging, and PKI)
SERVICE=sm-kms air

# Identity services
SERVICE=identity-authz air
SERVICE=identity-idp air
SERVICE=identity-rp air
SERVICE=identity-rs air
SERVICE=identity-spa air
```

Air watches `internal/`, `cmd/`, `pkg/`, and `api/` directories.
Build output goes to `tmp/main` (excluded from git).
The server automatically runs with `--dev` flag (SQLite in-memory, debug logging).

> **Note**: air requires the `SERVICE` environment variable to be set.
> On Windows PowerShell use: `$env:SERVICE="sm-kms"; air`

### Access the Application

- **API Documentation**: <https://localhost:8080/ui/swagger>
- **Health Checks**: <https://localhost:9090/admin/api/v1/livez>, <https://localhost:9090/admin/api/v1/readyz>
- **Grafana**: <http://localhost:3000> (admin/admin)

---

## Verification

### Run Full Verification

```bash
# Check all tool versions
echo "=== Tool Versions ==="
go version
docker --version
docker compose version
python3 --version
node --version
golangci-lint --version
gofumpt --version
pre-commit --version
cspell --version

# Optional tools
java -version 2>/dev/null || echo "Java not installed (optional)"
trivy --version 2>/dev/null || echo "Trivy not installed (optional)"
nuclei --version 2>/dev/null || echo "Nuclei not installed (optional)"
act --version 2>/dev/null || echo "Act not installed (optional)"

# Project verification
echo "=== Project Build ==="
go build ./...

echo "=== Tests ==="
go test ./... -cover -short

echo "=== Linting ==="
golangci-lint run --timeout=10m

echo "=== Pre-commit Hooks ==="
pre-commit run --all-files
```

See [ENG-HANDBOOK.md Section 11.2 Quality Gates](ENG-HANDBOOK.md#112-quality-gates) for mandatory pre-commit quality gates, coverage targets (≥95% production, ≥98% infrastructure), and the full validation checklist.

---

## Troubleshooting

### Common Issues

**Go tools not found in PATH:**

```bash
export PATH=$PATH:$(go env GOPATH)/bin
# Add to shell profile for persistence
```

**Docker permission issues (Linux):**

```bash
sudo usermod -aG docker $USER
# Logout and login again
```

**Pre-commit hooks not working:**

```bash
pre-commit install --force
pre-commit clean
```

**PowerShell execution policy reset after reboot (Windows):**

```powershell
Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned -Force
```

**testcontainers-go fails on Windows:**

```text
Error: "testcontainers-go does not support rootless Docker"
Solution: Ensure Docker Desktop is running (not just installed)
```

### Getting Help

- Check [README.md](../README.md) for application documentation
- Check GitHub Issues for known problems
- Run diagnostic commands shown in Verification section

---

## Gatling Load Tests (Optional)

For performance testing, the project includes Gatling tests in `test/load/`.

### Prerequisites

- Java 21 LTS
- Maven 3.9+ (or use included Maven Wrapper)

### Running Load Tests

```bash
cd test/load

# Using Maven Wrapper (recommended - no Maven install needed)
./mvnw gatling:test

# Or with Maven installed
mvn gatling:test
```

### JDK Configuration for Gatling

Create `.mvn/jvm.config` in `test/load/` directory:

```properties
--java-home
/path/to/your/jdk21
```

Or set `JAVA_HOME`:

```bash
export JAVA_HOME=/path/to/jdk21
```

See [test/load/README.md](../test/load/README.md) for detailed Gatling documentation.

---

## Security Testing (Optional)

### Manual Nuclei Scanning

```bash
# Start services first (SUITE-level for full deployment)
cd deployments/cryptoutil
docker compose up -d

# Wait for services to be ready (30-60 seconds)
sleep 60

# Quick scan
nuclei -target https://localhost:8080/ -severity info,low

# Comprehensive scan
nuclei -target https://localhost:8080/ -severity medium,high,critical

# Update templates before scanning
nuclei -update-templates
```

### Container Vulnerability Scanning

```bash
# Scan Docker images
trivy image cryptoutil:latest
```

---

This setup guide ensures you have all the tools needed for cryptoutil development. The project includes automated scripts and configurations to make the setup process as smooth as possible across all supported platforms.

## Architecture References

For canonical documentation on architectural decisions described in this guide:

| Topic | ENG-HANDBOOK.md Section |
|-------|-------------------------|
| Version requirements | [Section 2.2 Architecture Strategy](ENG-HANDBOOK.md#22-architecture-strategy) |
| Go project structure | [Section 4.4.1 Go Project Structure](ENG-HANDBOOK.md#441-go-project-structure) |
| Service framework pattern | [Section 5.1 Service Framework Pattern](ENG-HANDBOOK.md#51-service-framework-pattern) |
| Security and cryptography | [Section 6 Security Architecture](ENG-HANDBOOK.md#6-security-architecture) |
| Database strategy | [Section 7 Data Architecture](ENG-HANDBOOK.md#7-data-architecture) |
| API architecture (OpenAPI) | [Section 8 API Architecture](ENG-HANDBOOK.md#8-api-architecture) |
| Observability (OTel) | [Section 9.4 Telemetry Strategy](ENG-HANDBOOK.md#94-telemetry-strategy) |
| CI/CD workflows | [Section 9.7 CI/CD Workflow Architecture](ENG-HANDBOOK.md#97-cicd-workflow-architecture) |
| Testing strategy | [Section 10 Testing Architecture](ENG-HANDBOOK.md#10-testing-architecture) |
| Quality gates | [Section 11.2 Quality Gates](ENG-HANDBOOK.md#112-quality-gates) |
| Code quality / linting | [Section 11.3 Code Quality Standards](ENG-HANDBOOK.md#113-code-quality-standards) |
| Deployment architecture | [Section 12 Deployment Architecture](ENG-HANDBOOK.md#12-deployment-architecture) |
| Development practices | [Section 14 Development Practices](ENG-HANDBOOK.md#14-development-practices) |
