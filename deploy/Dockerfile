FROM golang:1.27-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/aerodesk-engine ./cmd/aerodesk-engine

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/aerodesk-engine /aerodesk-engine
EXPOSE 3000
ENTRYPOINT ["/aerodesk-engine"]
CMD ["relay", "--listen", "0.0.0.0:3000"]
