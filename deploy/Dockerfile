# Build: docker build -f deploy/Dockerfile -t snatchpark-vpn .
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/spvpn-server ./server/cmd/spvpn-server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/spvpn-server /usr/bin/spvpn-server
COPY deploy/config.example.yaml /etc/spvpn/server.yaml
WORKDIR /data
VOLUME /data
ENV SPVPN_DB_PATH=/data/spvpn.db
EXPOSE 8080/tcp 3478/udp 49160-49360/udp
ENTRYPOINT ["/usr/bin/spvpn-server", "-config", "/etc/spvpn/server.yaml"]
