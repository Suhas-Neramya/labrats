FROM golang:1.26.10
WORKDIR /app
COPY . /app/
RUN go build -o server ./cmd/server
ENV DATA_DIR=/app/.govai-data
EXPOSE 8080
CMD ["./server"]
