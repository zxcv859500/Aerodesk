FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/aerodesk-engine ./cmd/aerodesk-engine \
    && mkdir -p /out/aerodesk-data \
    && chmod 700 /out/aerodesk-data \
    && chown 65532:65532 /out/aerodesk-data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/aerodesk-engine /aerodesk-engine
COPY --from=build --chown=65532:65532 --chmod=0700 /out/aerodesk-data /var/lib/aerodesk
EXPOSE 3000
ENTRYPOINT ["/aerodesk-engine"]
CMD ["relay", "--listen", "0.0.0.0:3000"]
