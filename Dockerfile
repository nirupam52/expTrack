FROM node:24-alpine AS frontend-development
WORKDIR /app
COPY frontend/package*.json ./
RUN npm ci
COPY frontend .
EXPOSE 5173
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]

FROM frontend-development AS frontend-build
RUN npm run build

FROM golang:1.27.5-alpine AS go-build
WORKDIR /src
COPY backend/go/go.mod backend/go/go.sum ./
RUN go mod download
COPY backend/go/ ./
COPY --from=frontend-build /app/build ./cmd/exptrack/web
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -tags=embedweb -trimpath -o /exptrack ./cmd/exptrack

FROM scratch AS go-binary
COPY --from=go-build /exptrack /exptrack

FROM go-binary AS go-runtime
COPY --from=go-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
EXPOSE 8080
USER 10001:10001
ENTRYPOINT ["/exptrack"]
