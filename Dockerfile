# Build stage: a static binary, no cgo needed thanks to modernc.org/sqlite.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /notities ./cmd/notities
RUN mkdir /data

# Run stage: only the binary, running as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /notities /notities
COPY --from=build --chown=nonroot:nonroot /data /data
ENV NOTITIES_ADDR=:8080 \
    NOTITIES_DATA=/data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/notities"]
