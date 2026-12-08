# syntax=docker/dockerfile:1
FROM node:22.18.0-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.29-alpine-slim
ENV API_TARGET=http://backend:8080 NGINX_ENVSUBST_FILTER=API_TARGET
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 5173
