FROM python:3.11-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    WHISPER_MODEL=small \
    WHISPER_COMPUTE_TYPE=int8 \
    WHISPER_THREADS=4 \
    CT2_EN_RU_REPO=jiangzhuo9357/opus-mt-en-ru-ct2 \
    HF_HOME=/cache

# Zero PyTorch! Uses CTranslate2 (bundled with faster-whisper) + tiny 2MB sentencepiece for EN->RU
RUN pip install --no-cache-dir -i https://mirrors.aliyun.com/pypi/simple/ --trusted-host mirrors.aliyun.com \
    faster-whisper==1.1.0 sentencepiece==0.2.0
RUN pip install --no-cache-dir -i https://mirrors.aliyun.com/pypi/simple/ --trusted-host mirrors.aliyun.com \
    requests

WORKDIR /app
COPY server.py /app/server.py

EXPOSE 8097
VOLUME ["/cache"]

CMD ["python", "/app/server.py"]
