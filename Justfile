set dotenv-load := true

default:
    @just --list

build: web-build
    rm -rf internal/static/dist && cp -r web/build internal/static/dist
    go build -o bin/server ./cmd/server

run: build
    # Create .env with API_KEYS set, e.g. "test-key-value" or "optional-name:test-key-value"
    bin/server

dev:
    ENV=development go run cmd/server/main.go

check:
    go vet ./...
    go test ./... -count=1

test:
    go test ./... -v

# Web frontend recipes
web-install:
    cd web && bun install

web-dev:
    cd web && bun run dev

web-build:
    cd web && bun run build

web-check:
    cd web && bun run check && bun run lint

bruno:
    cd api && bunx @usebruno/cli run . --env development

# Build and run Docker container (Ctrl+C to stop and remove)
docker:
    #!/usr/bin/env bash
    set -euo pipefail
    
    IMAGE="go-kalshi-gateway:local"
    CONTAINER="go-kalshi-gateway-dev"
    
    # Build image
    echo "Building Docker image..."
    docker build -t "$IMAGE" .
    
    # Prepare environment variables
    ENV_ARGS=""
    if [ -n "${API_KEYS:-}" ]; then
        ENV_ARGS="-e API_KEYS=$API_KEYS"
    fi
    
    # Cleanup function
    cleanup() {
        echo -e "\nStopping and removing container..."
        docker stop "$CONTAINER" 2>/dev/null || true
        docker rm "$CONTAINER" 2>/dev/null || true
        exit 0
    }
    
    # Set trap to cleanup on Ctrl+C
    trap cleanup INT TERM
    
    # Remove any existing container with same name
    docker rm -f "$CONTAINER" 2>/dev/null || true
    
    # Run container
    echo "Starting container..."
    docker run --name "$CONTAINER" -p 8080:8080 $ENV_ARGS "$IMAGE"
    
    # Cleanup if container exits normally
    cleanup

# Run Go benchmarks (in-process)
bench-go:
    go test -bench=. -benchmem ./internal/server/

# Run vegeta benchmark: just bench [rate[/duration]] [--tickers N] [--notfound P%] [--errors P%] [--latency <lat>[/<jitter>]] [--cache <multiplier>] [--logs [level]] [-- vegeta-args...]
[script("bun")]
bench *args:
    const args = "{{args}}".split(" ").filter(Boolean);

    // Parse rate (50k, 10_000, 10000) and duration (10s, 1m)
    const parseNum = (s: string) => {
      s = s.replace(/_/g, "");
      const m = s.match(/^(\d+(?:\.\d+)?)(k|m)?$/i);
      if (!m) return NaN;
      const [, n, u] = m;
      return parseFloat(n) * (u?.toLowerCase() === "k" ? 1000 : u?.toLowerCase() === "m" ? 1000000 : 1);
    };

    // Parse percentage (5%, 0.05, .05)
    const parsePercent = (s: string) => {
      if (s.endsWith("%")) return parseFloat(s) / 100;
      return parseFloat(s);
    };

    // Find a free port
    const findFreePort = async (): Promise<number> => {
      const server = Bun.listen({
        hostname: "127.0.0.1",
        port: 0,
        socket: {
          data() {},
          open() {},
          close() {},
          drain() {},
        },
      });
      const port = server.port;
      server.stop();
      return port;
    };

    // Defaults
    let rate = 50000, duration = "10s", errorRate = 0;
    let tickers = 1000, notFoundRate = 0.02;
    let latency: string | null = null, jitter = "2ms";
    let cacheMultiplier: string | null = null; // null = server default (1.0), "0" disables
    let logLevel: string | null = null; // null = no logs, otherwise error/warn/info/debug
    let vegetaArgs: string[] = []; // extra args passed to vegeta after --

    // Parse args
    for (let i = 0; i < args.length; i++) {
      const arg = args[i];
      if (arg === "--tickers") { tickers = parseInt(args[++i]) || tickers; continue; }
      if (arg === "--notfound") { notFoundRate = parsePercent(args[++i]); continue; }
      if (arg === "--errors") { errorRate = parsePercent(args[++i]); continue; }
      if (arg === "--latency") {
        const [l, j] = args[++i].split("/");
        latency = l; if (j) jitter = j;
        continue;
      }
      if (arg === "--cache") {
        const next = args[i + 1];
        // Handle multiplier like "0", "0.5", "1.5"
        if (next && !next.startsWith("--")) {
          cacheMultiplier = next;
          i++;
        } else {
          cacheMultiplier = "0"; // --cache alone means disable
        }
        continue;
      }
      if (arg === "--logs") {
        const next = args[i + 1];
        // Check if next arg is a valid log level
        if (next && ["debug", "info", "warn", "error"].includes(next.toLowerCase())) {
          logLevel = next.toLowerCase();
          i++;
        } else {
          logLevel = "error"; // --logs alone defaults to error
        }
        continue;
      }
      if (arg === "--") {
        // Everything after -- is passed to vegeta
        vegetaArgs = args.slice(i + 1);
        break;
      }
      // Positional: rate[/duration]
      const [r, d] = arg.split("/");
      rate = parseNum(r) || rate;
      if (d) duration = d;
    }

    // Find free port
    const port = await findFreePort();
    const baseURL = `http://localhost:${port}`;

    // Zipf distribution (s=1.2) for realistic traffic
    const zipfS = 1.2;
    const weights = Array.from({ length: tickers }, (_, i) => 1 / Math.pow(i + 1, zipfS));
    const totalWeight = weights.reduce((a, b) => a + b, 0);
    const cumulativeWeights = weights.map((sum => (w: number) => sum += w)(0));

    const pickTicker = () => {
      const r = Math.random() * totalWeight;
      const idx = cumulativeWeights.findIndex(cw => cw >= r);
      return idx === -1 ? tickers - 1 : idx;
    };

    // Generate weighted targets (10k lines, vegeta cycles through them)
    const targetCount = 10000;
    let invalidCount = 0;
    const targetLines: string[] = [];
    for (let i = 0; i < targetCount; i++) {
      if (Math.random() < notFoundRate) {
        targetLines.push(`GET ${baseURL}/v1/markets/INVALID-${String(i).padStart(5, "0")}`);
        invalidCount++;
      } else {
        const tickerIdx = pickTicker();
        targetLines.push(`GET ${baseURL}/v1/markets/MOCK-${String(tickerIdx + 1).padStart(4, "0")}`);
      }
    }
    const targets = targetLines.join("\n");

    const $ = async (cmd: string[]) => {
      const p = Bun.spawn(cmd, { stdout: "inherit", stderr: "inherit" });
      const code = await p.exited;
      if (code !== 0) process.exit(code);
    };

    // Build
    console.log("Building server...");
    await $(["go", "build", "-o", "bin/server", "./cmd/server"]);

    // Start server on random port
    const env: Record<string, string> = {
      ...process.env as Record<string, string>,
      PORT: port.toString(),
      MOCK_MODE: "true",
      MOCK_ERROR_RATE: errorRate.toString(),
      API_KEYS: "bench:bench-key",
      RATE_LIMIT_RPS: "1000000",
      RATE_LIMIT_BURST: "1000000",
    };
    if (latency) { env.MOCK_LATENCY = latency; env.MOCK_JITTER = jitter; }
    if (cacheMultiplier !== null) { env.CACHE_TTL_MULTIPLIER = cacheMultiplier; }
    if (logLevel) { env.LOG_LEVEL = logLevel.toUpperCase(); }

    // Capture logs and stderr to detect startup failures
    const serverLogs: string[] = [];
    const serverErrors: string[] = [];
    const captureOutput = logLevel !== null;

    const server = Bun.spawn(["./bin/server"], {
      env,
      stdout: captureOutput ? "pipe" : "ignore",
      stderr: "pipe", // Always capture stderr to detect failures
    });

    // Collect logs asynchronously
    if (captureOutput) {
      const readStream = async (stream: ReadableStream<Uint8Array> | null) => {
        if (!stream) return;
        const reader = stream.getReader();
        const decoder = new TextDecoder();
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;
          const text = decoder.decode(value);
          for (const line of text.split("\n").filter(Boolean)) {
            serverLogs.push(line);
          }
        }
      };
      readStream(server.stdout);
    }

    // Always collect stderr
    const readStderr = async (stream: ReadableStream<Uint8Array> | null) => {
      if (!stream) return;
      const reader = stream.getReader();
      const decoder = new TextDecoder();
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        const text = decoder.decode(value);
        for (const line of text.split("\n").filter(Boolean)) {
          serverErrors.push(line);
          if (captureOutput) serverLogs.push(line);
        }
      }
    };
    readStderr(server.stderr);

    let serverExited = false;
    server.exited.then((code) => {
      serverExited = true;
      if (!serverReady) {
        console.log(`\n❌ Server process exited unexpectedly with code ${code}`);
        if (serverErrors.length > 0) {
          console.log("\nServer errors:");
          for (const err of serverErrors) {
            console.log(err);
          }
        }
      }
    });

    const cleanup = () => { try { server.kill(); } catch {} };
    process.on("exit", cleanup);
    process.on("SIGINT", () => { cleanup(); process.exit(1); });

    // Wait for health and validate server is responding correctly
    process.stdout.write(`Starting server on port ${port}...`);
    let serverReady = false;
    const startTime = Date.now();
    
    for (let i = 0; i < 50; i++) {
      // Check if server process died
      if (serverExited) {
        cleanup();
        process.exit(1);
      }

      try {
        const healthURL = `${baseURL}/health`;
        const r = await fetch(healthURL);
        
        if (r.ok) {
          // Make a test request to verify it's the right server binary
          const testURL = `${baseURL}/v1/markets/MOCK-0001`;
          const testResp = await fetch(testURL, {
            headers: { "Authorization": "Bearer bench-key" }
          });
          
          if (testResp.ok || testResp.status === 404) {
            serverReady = true;
            const elapsed = Date.now() - startTime;
            console.log(` ready (${elapsed}ms)`);
            break;
          } else {
            console.log(`\n❌ Unexpected response from server: ${testResp.status}`);
            cleanup();
            process.exit(1);
          }
        }
      } catch (e) {
        // Connection failed, server not ready yet
      }
      
      process.stdout.write(".");
      await Bun.sleep(100);
    }

    if (!serverReady) {
      console.log("\n❌ Server failed to start within timeout period");
      if (serverErrors.length > 0) {
        console.log("\nServer errors:");
        for (const err of serverErrors) {
          console.log(err);
        }
      }
      cleanup();
      process.exit(1);
    }

    const vegeta = (attackArgs: string[], report?: string[]) => {
      const fullArgs = [
        "vegeta", "attack",
        "-header", "Authorization: Bearer bench-key",
        ...vegetaArgs,
        ...attackArgs,
      ];
      const attack = Bun.spawn(fullArgs, {
        stdin: new TextEncoder().encode(targets),
      });
      if (!report) return attack.exited;
      const rep = Bun.spawn(["vegeta", "report", ...report], { stdin: attack.stdout, stdout: "inherit" });
      return rep.exited;
    };

    // Warmup (silent)
    process.stdout.write("Warming up...");
    await vegeta(["-rate=1000", "-duration=2s"]);
    console.log(" done\n");

    // Print config
    console.log("Benchmark Configuration:");
    console.log(`  Rate:       ${rate.toLocaleString()} req/s`);
    console.log(`  Duration:   ${duration}`);
    console.log(`  Tickers:    ${tickers.toLocaleString()} (Zipf s=${zipfS})`);
    if (latency) console.log(`  Upstream:   ${latency} ± ${jitter}`);
    console.log(`  Not Found:  ${(notFoundRate * 100).toFixed(1)}%`);
    if (errorRate > 0) console.log(`  Errors:     ${(errorRate * 100).toFixed(1)}%`);
    if (cacheMultiplier !== null) console.log(`  Cache:      ${cacheMultiplier === "0" ? "disabled" : cacheMultiplier + "x"}`);
    if (vegetaArgs.length > 0) console.log(`  Vegeta:     ${vegetaArgs.join(" ")}`);
    if (logLevel) console.log(`  Log Level:  ${logLevel}`);
    console.log("");
    console.log("━".repeat(70));

    const histBuckets = "[0,100us,250us,500us,1ms,2.5ms,5ms,10ms,25ms,50ms,100ms]";
    await vegeta([`-rate=${rate}`, `-duration=${duration}`], ["-type=text"]);
    console.log("");
    await vegeta([`-rate=${rate}`, `-duration=${duration}`], [`-type=hist${histBuckets}`]);

    // Output server logs before cleanup
    if (serverLogs.length > 0) {
      console.log("");
      console.log("━".repeat(70));
      console.log(`Server Logs (${serverLogs.length} lines):`);
      console.log("━".repeat(70));
      for (const line of serverLogs) {
        console.log(line);
      }
    }

    cleanup();
    process.exit(0);
