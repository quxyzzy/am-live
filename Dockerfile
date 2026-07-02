FROM golang:1.24.2 AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /out/am-live ./cmd/am-live

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/am-live /am-live

EXPOSE 8080

ENTRYPOINT ["/am-live"]
