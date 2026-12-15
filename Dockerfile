FROM node:24-alpine AS frontend-development
WORKDIR /app
COPY frontend/package*.json ./
RUN npm ci
COPY frontend .
EXPOSE 5173
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]

FROM frontend-development AS frontend-build
RUN npm run build

# Take only Maven from the official image so the build JDK can be pinned independently.
FROM maven:3.9.16-eclipse-temurin-25-alpine AS maven-distribution

FROM eclipse-temurin:25.0.5.1_2-jdk-alpine AS backend-development
COPY --from=maven-distribution /usr/share/maven /usr/share/maven
ENV PATH="/usr/share/maven/bin:${PATH}"
WORKDIR /app
COPY backend/pom.xml .
RUN --mount=type=cache,target=/root/.m2 mvn dependency:go-offline -q
COPY backend/src src
EXPOSE 8080
CMD ["mvn", "spring-boot:run"]

FROM backend-development AS backend-build
COPY --from=frontend-build /app/build src/main/resources/static
RUN --mount=type=cache,target=/root/.m2 mvn package -DskipTests -q

FROM eclipse-temurin:25.0.5.1_2-jre-alpine
WORKDIR /app
RUN addgroup -S -g 10001 exptrack \
	&& adduser -S -D -H -u 10001 -G exptrack exptrack
COPY --from=backend-build --chown=exptrack:exptrack /app/target/backend-*.jar app.jar
EXPOSE 8080
USER exptrack
ENTRYPOINT ["java", "-jar", "app.jar"]
