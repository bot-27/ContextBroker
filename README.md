# Code Context Broker

> An autonomous local background engine that maps your code in real-time, helping AI tools and developers instantly understand code structures and dependencies.

---

## 💡 What is Code Context Broker? (In Short)

Think of **Code Context Broker** as a smart, automatic GPS map for your codebase that runs quietly in the background while you code:

* 🔍 **Maps Your Code:** It reads all your code files and builds an accurate, live index of every function, class, type, and variable—including how they connect and call each other.
* ⚡ **Updates Instantly as You Type:** Every time you save a file, it updates its map in milliseconds without slowing down your computer.
* 💣 **Predicts Ripple Effects (Blast Radius):** If you edit or delete a function, it tells you exactly what other functions in your project will break.
* 🤖 **Supercharges AI Coding Tools:** It connects directly to AI tools (like Claude Desktop or Cursor via MCP) and HTTP apps so AI assistants can answer complex questions about your repository with zero guessing.

---

## 🚀 How to Use on Any Project

### 1. Global Installation (Recommended)

Install `broker` globally so you can run it from any terminal on any project:

```bash
go install github.com/bot-27/ContextBroker/cmd/broker@latest
```

---

### 2. Running on Any Project

Simply navigate (`cd`) into **any project folder** on your computer and launch the broker:

```bash
# Navigate to any project on your machine
cd D:/path/to/any-project

# Launch the broker on that directory
broker -dir .
```

Alternatively, run the compiled binary directly:
```bash
./broker.exe -dir D:/path/to/any-project
```

Upon launching, the broker will:
1. Create a persistent hidden directory `.contextbroker/` inside the target codebase to safely store persistent indexes (`context_broker.db`).
2. Automatically update `.gitignore` so index files are never committed to git.
3. Start the HTTP API server on non-standard port `http://localhost:7331`.
4. Launch a background file watcher to re-index changed files in real-time.

---

### 3. Command-Line Options

| Flag | Default | Description |
|---|---|---|
| `-dir` | `.` | Target codebase directory to monitor and index |
| `-port` | `7331` | Listening port for the HTTP REST API |
| `-mcp` | `false` | Enable Model Context Protocol (MCP) server over `stdio` |
| `-db` | `""` | Custom database path (defaults to `<dir>/.contextbroker/context_broker.db`) |

Example running on a custom port with MCP enabled:
```bash
broker -dir D:/my-project -port 9331 -mcp
```

---

### 4. Integrating with AI Editors & Assistants (MCP)

To connect the broker to AI desktop apps like **Claude Desktop** or **Cursor** using MCP, add the following to your MCP configuration file (e.g., `claude_desktop_config.json`):

```json
{
  "mcpServers": {
    "code-context-broker": {
      "command": "broker",
      "args": ["-dir", "D:\\path\\to\\your\\project", "-mcp"]
    }
  }
}
```

#### Available MCP Tools Exposed to AI Agents:
* `search_codebase`: Full-text BM25 search over symbol names, signatures, and docstrings.
* `get_symbol_definition`: Retrieve exact definitions, line ranges, signatures, and docstrings.
* `get_dependencies`: Query direct incoming callers and outgoing callees for a symbol.
* `get_blast_radius`: Analyze ripple impacts and upstream dependencies if a symbol changes.

---

### 5. HTTP REST API Reference

The broker runs a lightweight REST server on non-standard port `7331`. You can query endpoints directly using `curl` or HTTP clients:

#### **Full-Text Symbol Search**
```bash
curl "http://localhost:7331/api/v1/search?q=ProcessData&limit=10"
```

#### **Exact Symbol Lookup**
```bash
curl "http://localhost:7331/api/v1/symbol?name=HandleRequest"
```

#### **Dependency Edges (Incoming & Outgoing)**
```bash
curl "http://localhost:7331/api/v1/dependencies?id=42"
```

#### **Blast Radius Impact Analysis**
```bash
curl "http://localhost:7331/api/v1/blast-radius?id=42&depth=2"
```

---

## 🛠️ Project Overview & Architecture

The **Code Context Broker** is designed for modern, high-speed codebase comprehension. It operates as a local intelligence server that constantly understands your code structure without external dependencies.

```
┌──────────────────┐    ┌──────────────────┐    ┌──────────────────┐
│   File Watcher   │───▶│    AST Parser    │───▶│  SQLite Storage  │
│    (fsnotify)    │    │   (go/parser)    │    │ (FTS5 + WAL Mode)│
└──────────────────┘    └──────────────────┘    └──────────────────┘
                                                          ▲
                                                 ┌────────┴─────────┐
                                                 │   Gonum Graph    │
                                                 │  (PageRank / BFS)│
                                                 └──────────────────┘
                                                          ▲
                                        ┌─────────────────┴─────────────────┐
                                        │                                   │
                               ┌──────────────────┐                ┌──────────────────┐
                               │    MCP Server    │                │     HTTP API     │
                               │  (stdio/tools)   │                │   (REST / JSON)  │
                               └──────────────────┘                └──────────────────┘
```

### Core Components

1. **Storage Layer (`internal/db`):**
   - Built on pure-Go SQLite (`modernc.org/sqlite`, zero CGO compilation requirements).
   - Uses SQLite `WAL` mode for high-concurrency read/write operations.
   - Leverages `FTS5` virtual tables with synchronized triggers for sub-millisecond full-text code search.
   - All index state is persistently saved in `.contextbroker/context_broker.db` across system restarts.

2. **Parser Module (`internal/parser`):**
   - AST parser written using Go stdlib (`go/parser` and `go/ast`).
   - Extracts function/method declarations, struct/interface types, package variables, and constants.
   - Reconstructs exact type signatures, leading doc comments, and resolves call-expression nodes.

3. **Graph Engine (`internal/graph`):**
   - In-memory `gonum/graph/simple` directed graph synchronized with SQLite.
   - Computes **PageRank** power iterations to score symbol criticality across the project.
   - Implements **blast radius** calculations (upstream BFS traversal over incoming edges) to determine what breaks when a symbol is altered.

4. **Background Watcher (`internal/watcher`):**
   - Monitors directory changes recursively using `fsnotify`.
   - Employs a **500ms debouncing mechanism** to bundle rapid IDE auto-save spikes.
   - Compares MD5 file content hashes before parsing to ensure zero CPU overhead on unchanged saves.

---

## 🧪 Running Unit Tests

To execute unit tests across all packages:

```bash
go test ./... -v -count=1
```

All test suites (`db`, `parser`, `graph`, `watcher`) run in parallel with 100% pass rates.
