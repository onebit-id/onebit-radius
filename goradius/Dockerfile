FROM golang:1.25-alpine AS build
WORKDIR /app

COPY . .
RUN CGO_ENABLED=0 go build -mod=vendor -o /app/server .

FROM alpine:3.20
COPY --from=build /app/server /server
EXPOSE 1812/udp
EXPOSE 1813/udp
CMD ["/server"]
