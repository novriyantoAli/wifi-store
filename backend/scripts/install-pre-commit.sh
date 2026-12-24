#!/bin/bash

# Install pre-commit hooks script
set -e

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
config="$root/.pre-commit-config.yaml"

echo "Installing pre-commit hooks..."

# Check if pre-commit is available
if ! command -v pre-commit &> /dev/null; then
    echo "pre-commit not found. Installing..."

    # Prefer brew (system pips are often PEP 668-managed and refuse installs)
    if command -v brew &> /dev/null; then
        brew install pre-commit
    elif command -v uv &> /dev/null; then
        # uv builds the tool its own isolated environment: works on a distro whose
        # python3 ships no pip and no python3-venv, and needs no sudo.
        uv tool install pre-commit
        echo "Installed with uv; add ~/.local/bin to PATH if uv tool run cannot find it."
    elif command -v pip3 &> /dev/null; then
        pip3 install pre-commit
    elif command -v pip &> /dev/null; then
        pip install pre-commit
    else
        echo "Error: Could not install pre-commit. Please install it manually:"
        echo "  sudo apt install pre-commit"
        echo "  uv tool install pre-commit"
        echo "  or visit: https://pre-commit.com/#installation"
        exit 1
    fi
fi

# Install the git hook scripts against this backend config explicitly: the git
# hook runs from the repository root, where pre-commit would not discover it.
pre-commit install --config "$config"

# Install required Go tools
echo "Installing Go development tools..."
# Install golangci-lint if not available
if ! command -v golangci-lint &> /dev/null; then
    echo "Installing golangci-lint..."
    curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(go env GOPATH)/bin
else
    echo "golangci-lint already installed"
fi

echo "Pre-commit hooks installed successfully!"
echo "To run all hooks manually: pre-commit run --all-files"
echo "To skip hooks during commit: git commit --no-verify"
