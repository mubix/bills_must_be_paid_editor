FROM golang:1.27.4-bookworm AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY scripts ./scripts
COPY tests ./tests
COPY README.md LICENSE ./
COPY docs ./docs
ENV GOTOOLCHAIN=local
CMD ["sh", "scripts/check.sh"]
