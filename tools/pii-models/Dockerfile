# Build environment for `make pii-models`: downloads the extractor, trains the gate, exports both to ONNX.
FROM python:3.11-slim@sha256:7032841967d07aa3353905945dc186901c89b6b319c61425f4439f677a4a8a34
WORKDIR /work
RUN pip install --no-cache-dir torch==2.5.1 --index-url https://download.pytorch.org/whl/cpu
RUN echo "torch==2.5.1" > /constraints.txt
ENV PIP_CONSTRAINT=/constraints.txt
RUN pip install --no-cache-dir "transformers==4.46.3" "optimum[onnxruntime]==1.23.3" onnxruntime==1.20.1 \
    huggingface_hub sentencepiece protobuf accelerate "numpy<2" onnx
RUN pip install --no-cache-dir "pyarrow==19.0.1"
