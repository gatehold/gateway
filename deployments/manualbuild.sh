#!/bin/bash
set -e

# Manual build script for the Gatehold gateway
# Builds and pushes the image to ghcr.io/gatehold/gateway (docker login ghcr.io first)

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

cd "$PROJECT_ROOT"

# Get version from pkg/version/version.json
VERSION=$(jq -r '.version' pkg/version/version.json)
if [ -z "$VERSION" ] || [ "$VERSION" = "null" ]; then
    echo "Error: Could not read version from pkg/version/version.json"
    exit 1
fi

IMAGE_NAME="ghcr.io/gatehold/gateway"
MAJOR_VERSION=$(echo "$VERSION" | cut -d. -f1)

echo "========================================"
echo "Building the Gatehold gateway"
echo "Version: $VERSION"
echo "Image: $IMAGE_NAME"
echo "========================================"

# Run tests first
echo ""
echo "Running tests..."
go test ./... -v

# Build Go binary locally to verify compilation
echo ""
echo "Verifying Go build..."
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /tmp/controller-test ./cmd/controller
rm -f /tmp/controller-test
echo "Go build OK"

# Check for a ghcr.io login
echo ""
echo "Checking the ghcr.io login..."
if ! grep -q '"ghcr.io"' ~/.docker/config.json 2>/dev/null; then
    echo "Not logged in to ghcr.io. Please run: docker login ghcr.io"
    exit 1
fi
echo "ghcr.io login OK"

# Build Docker image for linux/amd64
echo ""
echo "Building Docker image for linux/amd64..."
docker build \
    --platform linux/amd64 \
    -f deployments/Dockerfile \
    -t "$IMAGE_NAME:$VERSION" \
    -t "$IMAGE_NAME:${MAJOR_VERSION}.x" \
    -t "$IMAGE_NAME:latest" \
    .

# Push to ghcr.io
echo ""
echo "Pushing to ghcr.io..."
docker push "$IMAGE_NAME:$VERSION"
docker push "$IMAGE_NAME:${MAJOR_VERSION}.x"
docker push "$IMAGE_NAME:latest"

echo ""
echo "========================================"
echo "Build and push complete!"
echo "Tags pushed:"
echo "  - $IMAGE_NAME:$VERSION"
echo "  - $IMAGE_NAME:${MAJOR_VERSION}.x"
echo "  - $IMAGE_NAME:latest"
echo "========================================"
