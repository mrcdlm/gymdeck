# syntax=docker/dockerfile:1

FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS build
# Das Go-Image erlaubt sonst nur seine eigene Version und würde die toolchain-Zeile in go.mod ignorieren.
ENV GOTOOLCHAIN=auto CGO_ENABLED=0
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/gymdeck ./cmd/gymdeck \
 && mkdir /out/data

FROM gcr.io/distroless/static-debian13
COPY --from=build /out/gymdeck /app/gymdeck
COPY --from=build --chown=10001:10001 /out/data /data
USER 10001:10001
ENV DATA_DIR=/data PORT=8080
EXPOSE 8080
VOLUME ["/data"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["/app/gymdeck", "healthcheck"]
ENTRYPOINT ["/app/gymdeck"]
CMD ["serve"]
