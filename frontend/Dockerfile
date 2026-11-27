FROM node:22.18.0
WORKDIR /app
COPY package.json package-lock.json /app/
RUN npm ci
COPY --exclude=node_modules . /app/
EXPOSE 5173
CMD ["npm", "run", "dev", "--", "--host", "0.0.0.0"]
