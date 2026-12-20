FROM node:24-alpine AS console
WORKDIR /work/web
RUN npm install --global pnpm@11.25.0
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
COPY src/infra/mqtt/report_test.go /work/src/infra/mqtt/
RUN pnpm test && pnpm build

FROM golang:1.26-alpine AS backend
WORKDIR /work/src
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY src/ ./
COPY --from=console /work/src/iface/dist ./iface/dist
ENV CGO_ENABLED=0
RUN go test ./... && go build -trimpath -ldflags="-s -w" -o /mcgrid .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /data && chown 10001:10001 /data
ENV MCGRID_ADDR=:8080 MCGRID_DATA=/data
COPY --from=backend /mcgrid /usr/local/bin/mcgrid
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/mcgrid"]
