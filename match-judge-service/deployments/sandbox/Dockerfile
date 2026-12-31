# Sandbox runtime images for match-judge-service.
# Add language-specific third-party dependencies below each stage.

FROM python:3.13-slim AS python
RUN pip install --no-cache-dir numpy
WORKDIR /workspace

FROM node:22-bookworm-slim AS javascript
WORKDIR /workspace

FROM gcc:14-bookworm AS cpp
WORKDIR /workspace

FROM rust:1-bookworm-slim AS rust
WORKDIR /workspace
