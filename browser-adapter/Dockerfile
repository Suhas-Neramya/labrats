# syntax=docker/dockerfile:1
# The official Playwright image already holds Chromium and its system libraries.
FROM mcr.microsoft.com/playwright:v1.65.1-noble
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev
COPY server.js ./
# Cloud Run sends traffic from outside the container, so listen on all interfaces.
# The service is deployed private; callers need an IAM identity token.
ENV HOST=0.0.0.0 PORT=8080
USER pwuser
EXPOSE 8080
CMD ["node", "server.js"]
