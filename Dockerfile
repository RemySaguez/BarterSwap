FROM golang:1.22-bookworm AS build

WORKDIR /app

COPY go.mod ./
RUN go mod download

COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux go build -o /barterswap .

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /
COPY --from=build /barterswap /barterswap

EXPOSE 8080

ENTRYPOINT ["/barterswap"]