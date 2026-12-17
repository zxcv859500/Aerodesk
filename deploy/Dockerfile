FROM golang:1.27.5-bookworm@sha256:d4287285014a0f2664e06158c254c19ac707abbdc2120e66cf6a5b6b6d29ed8f AS build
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

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/aerodesk-engine /aerodesk-engine
COPY --from=build --chown=65532:65532 --chmod=0700 /out/aerodesk-data /var/lib/aerodesk
EXPOSE 3000
ENTRYPOINT ["/aerodesk-engine"]
CMD ["relay", "--listen", "0.0.0.0:3000"]
