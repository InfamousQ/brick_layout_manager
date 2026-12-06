# The image apply.build builds and runs (Dockerfile build mode).
#
# It lives at the repository root because apply.build documents no setting for
# a Dockerfile in a subfolder: it clones the repo and builds from the root.
#
# Works with the classic Docker builder too (no BuildKit-only features), since
# apply.build doesn't say which builder it uses.

FROM golang:1.27.4 AS build
WORKDIR /src
# Dependencies first, so they're cached until go.mod / go.sum change.
COPY go.mod go.sum ./
RUN go mod download
COPY . ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/app

# Minimal runtime: no shell or package manager, runs as a non-root user.
FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /app
COPY --from=build /out/app /app/app
COPY frontend/public /app/frontend/public
ENV PORT=8080 \
    FRONTEND_DIR=/app/frontend/public
EXPOSE 8080
USER nonroot:nonroot
# Same check as apply.build's: HEAD /api/health, 2xx within 3 s.
HEALTHCHECK --interval=30s --timeout=3s --start-period=20s --retries=3 \
  CMD ["/app/app", "healthcheck"]
ENTRYPOINT ["/app/app"]
