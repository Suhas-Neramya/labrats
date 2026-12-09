# Local PII models (gate and extractor) as an internal HTTP service. Weights are not in the image:
# mount the output of `make pii-models` at /models (compose bind mount, or a Cloud Storage volume on Cloud Run).
FROM python:3.11-slim@sha256:7032841967d07aa3353905945dc186901c89b6b319c61425f4439f677a4a8a34
RUN pip install --no-cache-dir onnxruntime==1.20.1 tokenizers==0.20.3 numpy==1.26.4 \
    && useradd --system --uid 10001 pii
WORKDIR /app
COPY server.py .
USER pii
ENV PII_MODELS_DIR=/models PII_ADDR=0.0.0.0:8090 PYTHONUNBUFFERED=1
EXPOSE 8090
HEALTHCHECK --interval=5s --timeout=3s --start-period=90s --retries=24 \
  CMD python -c "import urllib.request as u; u.urlopen('http://127.0.0.1:8090/healthz', timeout=2)"
CMD ["python", "server.py"]
