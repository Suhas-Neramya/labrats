# syntax=docker/dockerfile:1
FROM node:22.18.0-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.29-alpine-slim
ENV API_TARGET=http://backend:8080 API_HOST=\$http_host API_RESOLVER=127.0.0.11 NGINX_ENVSUBST_FILTER="API_(TARGET|HOST|RESOLVER)"
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 5173
