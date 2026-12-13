FROM golang:1.26 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/dta32-site-backend ./cmd/dta32-site-backend

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /app/dta32-site-backend /dta32-site-backend
ENTRYPOINT ["/dta32-site-backend"]
