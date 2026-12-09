# syntax=docker/dockerfile:1
FROM mcr.microsoft.com/playwright:v1.65.1-noble
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev
COPY server.js ./
# Cloud Run sends traffic from outside the container, so listen on all interfaces.
ENV HOST=0.0.0.0 PORT=8080
USER pwuser
EXPOSE 8080
CMD ["node", "server.js"]
