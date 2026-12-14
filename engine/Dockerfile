# build C++ engine
FROM ubuntu:24.04 AS builder

RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential cmake pkg-config \
    libprotobuf-dev protobuf-compiler \
    libgrpc++-dev protobuf-compiler-grpc \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY proto/ ./proto/
COPY engine/ ./engine/

RUN mkdir -p engine/src/generated && \
    protoc -I=proto \
        --cpp_out=engine/src/generated \
        --grpc_out=engine/src/generated \
        --plugin=protoc-gen-grpc=$(which grpc_cpp_plugin) \
        proto/simulation.proto

RUN rm -rf engine/build && mkdir -p engine/build && cd engine/build && \
    cmake .. && \
    cmake --build . --target engine_bin -j$(nproc)

RUN mkdir -p engine/build && cd engine/build && \
    cmake .. && \
    cmake --build . --target engine_bin -j$(nproc)

# minimal runtime image
FROM ubuntu:24.04

RUN apt-get update && apt-get install -y --no-install-recommends \
    libprotobuf32t64 libgrpc++1.51t64 \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY --from=builder /app/engine/build/engine_bin /app/engine_bin

EXPOSE 50052
CMD ["/app/engine_bin"]