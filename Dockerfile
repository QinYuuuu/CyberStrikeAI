FROM golang:1.25-bookworm AS go-toolchain

FROM node:22-bookworm-slim AS frontend
WORKDIR /app/web/frontend
COPY web/frontend/package.json web/frontend/package-lock.json ./
RUN npm ci
COPY web/frontend/index.html web/frontend/vite.config.mjs ./
COPY web/frontend/src ./src
RUN npm run build

FROM node:22-bookworm-slim AS base
RUN apt-get update && apt-get install -y --no-install-recommends \
    bash ca-certificates curl dnsutils git netcat-openbsd nmap \
    openssh-client procps python3 python3-venv ripgrep unzip wget \
    && rm -rf /var/lib/apt/lists/*
ENV VIRTUAL_ENV=/opt/venv
ENV PATH="/opt/venv/bin:${PATH}"
WORKDIR /app

FROM base AS build
COPY --from=go-toolchain /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:${PATH}"
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential libffi-dev libssl-dev python3-dev \
    && rm -rf /var/lib/apt/lists/*
COPY requirements.txt ./
RUN python3 -m venv /opt/venv \
    && pip install --no-cache-dir -r requirements.txt
COPY go.mod go.sum ./
ARG GOPROXY=https://goproxy.cn,direct
RUN go mod download
COPY . .
RUN go run ./cmd/build-runtime -root runtime/pi \
    && CGO_ENABLED=1 go build -trimpath -o /out/cyberstrike-ai ./cmd/server

FROM base AS runtime
# The payload builder and Go-based tool installation also use Go at runtime.
COPY --from=go-toolchain /usr/local/go /usr/local/go
ENV PATH="/usr/local/go/bin:/root/go/bin:${PATH}"
COPY --from=build /opt/venv /opt/venv
COPY --from=build /out/cyberstrike-ai /app/cyberstrike-ai
COPY --from=build /app/runtime/pi /app/runtime/pi
COPY config.example.yaml ./
COPY web/static ./web/static
COPY --from=frontend /app/web/static/app ./web/static/app
COPY tools ./tools
COPY roles ./roles
COPY skills ./skills
COPY agents ./agents
COPY knowledge_base ./knowledge_base
COPY mcp-servers ./mcp-servers
COPY internal/c2/payload_templates ./internal/c2/payload_templates
RUN mkdir -p data tmp log chat_uploads
EXPOSE 8080

HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=3 \
    CMD curl --noproxy '*' --fail --silent --max-time 2 \
        http://127.0.0.1:8080/ >/dev/null || exit 1

ENTRYPOINT ["/app/cyberstrike-ai"]
CMD ["-config", "/app/config.yaml", "--http"]
