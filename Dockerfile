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
COPY --from=frontend-build /app/build ./web
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o /exptrack .

FROM scratch AS go-binary
COPY --from=go-build /exptrack /exptrack

FROM maven:3.9-eclipse-temurin-21-alpine AS java-build
WORKDIR /app
COPY backend/pom.xml .
RUN --mount=type=cache,target=/root/.m2 mvn dependency:go-offline -q
COPY backend/src src
COPY --from=frontend-build /app/build src/main/resources/static
RUN --mount=type=cache,target=/root/.m2 mvn package -DskipTests -q

FROM eclipse-temurin:21-jre-alpine AS java-baseline
WORKDIR /app
RUN addgroup -S -g 10001 exptrack \
	&& adduser -S -D -H -u 10001 -G exptrack exptrack
COPY --from=java-build --chown=exptrack:exptrack /app/target/backend-*.jar app.jar
EXPOSE 8080
USER exptrack
ENTRYPOINT ["java", "-jar", "app.jar"]

FROM go-binary AS go-runtime
COPY --from=go-build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
EXPOSE 8080
USER 10001:10001
ENTRYPOINT ["/exptrack"]
