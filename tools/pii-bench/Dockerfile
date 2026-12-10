FROM python:3.11-slim
WORKDIR /bench
RUN pip install --no-cache-dir torch==2.5.1 --index-url https://download.pytorch.org/whl/cpu
RUN echo "torch==2.5.1" > /constraints.txt
ENV PIP_CONSTRAINT=/constraints.txt
RUN pip install --no-cache-dir "transformers==4.46.3" "optimum[onnxruntime]==1.23.3" onnxruntime==1.20.1 \
    scikit-learn sentence-transformers psutil sentencepiece protobuf accelerate "numpy<2" joblib pydantic tqdm
# gliner pins newer torch; install without deps so the CPU build stays
RUN pip install --no-cache-dir --no-deps gliner==0.2.13 gliner2 && pip install --no-cache-dir onnx || true
RUN pip install --no-cache-dir "pyarrow==19.0.1"
