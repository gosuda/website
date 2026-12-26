---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: A Lightweight Portal Go SDK Built on Multi-Relay Binding and Standard net.Listener'
description: A lightweight Portal client and CLI supporting the Go standard net.Listener interface, simultaneous multi-relay binding, end-to-end encryption (E2EE), and automatic session recovery.
language: en
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

Earlier, when introducing [Portal](https://github.com/gosuda/portal), we discussed the problems of the modern web. With the emergence of AI coding tools, anyone can now build a website, yet publishing it to the world still remains the exclusive domain of major platforms and cloud providers. Portal is a project that decouples web hosting from content creation and connects personal local services to the world through end-to-end encrypted relays, thereby returning the authority to publish back to individuals.

## Announcing Portalite

Today, I am announcing [Portalite](https://github.com/gosuda/portalite). Portalite is **an ultra-lightweight Portal client and Go SDK built with minimal dependencies**.

If Portal represents the philosophy of "how shall we change the web?", Portalite is the thinnest adhesive that attaches that philosophy to a developer's application. Without complex cloud configuration or deployment pipelines, developers can import the SDK and add only a few lines of code to integrate Portal ingress into their applications. The moment the application starts, a server that previously resided solely on localhost becomes a public service accessible from anywhere on the internet.

## 1. Public Ingress in Two Lines of Code

Portalite supports Go's standard [`net.Listener`](https://pkg.go.dev/net#Listener) interface. It operates immediately upon replacing the listener of an existing web framework or server code.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Zero-config:** No port forwarding, static IP addresses, or inbound firewall rules are required whatsoever.
- **Standard compatibility:** It is 100% compatible with all Go libraries that utilize the standard `net.Listener`, including `http.Server`, `grpc.Server`, Gin, Echo, and Chi.

## 2. Core Feature: Multi-Relay Binding

Because most tunneling tools rely on a single endpoint, the service becomes unavailable if the relay server fails. **Portalite operates by connecting simultaneously to multiple relay servers.**

- **Uninterrupted Failover:** Even if some relays go down or experience network latency, the remaining active relays continue accepting traffic through the same virtual listener.
- **Elimination of Single Point of Failure (SPOF):** As long as all relay sessions do not disconnect simultaneously, the application's `Accept()` loop is not interrupted.
- **End-to-End Encryption (E2EE):** Traffic is relayed in encrypted form, preventing relay servers from inspecting or tampering with the data.
- **Automatic Reconnection and Self-Healing:** Even during transient network interruptions or relay reboots, sessions and tokens are automatically renegotiated in the background to restore connectivity.

## 3. Immediate Usage with a Single CLI Command

For non-Go applications or rapid testing, it suffices to pass the port number via the CLI.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Immediately upon executing the command, multi-relay URLs are issued, making the service instantly accessible from the outside.

## 4. Lightweight yet Powerful Capabilities

- **Minimal dependencies:** By removing third-party dependencies, the resulting binary remains compact and builds rapidly.
- **TLS & UDP support:** In addition to TLS traffic such as HTTP and gRPC, UDP services such as game servers can be readily exposed via QUIC datagram backhaul.

## Getting Started

- GitHub repository: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Go package: `go get gosuda.org/portalite`