FROM python:3.13-slim
WORKDIR /app
COPY app.py .
USER 10001:10001
ENV HOST=0.0.0.0
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s CMD ["python", "-c", "import urllib.request; urllib.request.urlopen('http://127.0.0.1:8080/health', timeout=2).close()"]
CMD ["python", "app.py"]
