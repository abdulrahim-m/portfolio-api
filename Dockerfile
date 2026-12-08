FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
ENV PORTFOLIO_ENV=production PORTFOLIO_ADDR=:8080 PORTFOLIO_DB=/data/portfolio.db
VOLUME /data
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/server"]
