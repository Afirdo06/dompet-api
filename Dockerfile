FROM golang:1.22 AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/dompet ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/dompet /dompet
ENV ADDR=:8080 DATA_FILE=/data/dompet.json
VOLUME /data
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/dompet"]
