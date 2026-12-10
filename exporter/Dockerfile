FROM golang:1.26-alpine AS build
WORKDIR /src
COPY . .
RUN go build -o /ops-exporter .

FROM alpine:3.20
COPY --from=build /ops-exporter /usr/local/bin/ops-exporter
EXPOSE 9105
ENTRYPOINT ["ops-exporter"]
