# 1) Frontend: React + TypeScript compilado a estáticos.
FROM node:24-alpine AS web
WORKDIR /web
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

# 2) Backend: binario Go estático.
FROM golang:1.27-alpine AS api
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/server ./cmd/server

# 3) Imagen final: distroless, sin shell, usuario sin privilegios.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/server /server
COPY --from=web /web/dist /static
ENV PORT=8080 STATIC_DIR=/static DATA_DIR=/tmp/data
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
