# PortManager

A small cross-platform CLI that shows which process is listening on a given port — and optionally kills it.

## Usage

```bash
# Show the process on port 3000
port 3000

# Terminate the process on port 3000
port -k 3000
```

Output example:

```
port 3000 → node.exe (PID 12345)
```

## Quick Install

**Windows**

```bash
curl -L -o port.exe https://github.com/rafaelmuricy/PortManager/releases/download/0.0.1/port.exe
```

**Linux**

```bash
curl -L -o port https://github.com/rafaelmuricy/PortManager/releases/download/0.0.1/port && chmod +x port
```

Move the binary to a directory on your `PATH` to run it from anywhere.

## Build from source

Requires [Go](https://go.dev/) 1.21+.

```bash
cd go
go build -o port .
```
