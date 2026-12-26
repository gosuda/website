---
id: 33b4cfbec34c4d839daf853bf4a39b3e
author: Lemon Mint
title: 'Portalite: SDK ligero de Portal en Go basado en Multi-Relay Binding y el estándar net.Listener'
description: Cliente ligero de Portal y CLI compatible con la interfaz estándar net.Listener de Go, vinculación simultánea de múltiples relays, cifrado de extremo a extremo (E2EE) y recuperación automática de sesiones.
language: es
date: 2026-08-26T14:05:55.212694445Z
path: /portalite
go_package: gosuda.org/portalite
go_repourl: https://github.com/gosuda/portalite.git
category: network
---

Anteriormente, al presentar [Portal](https://github.com/gosuda/portal), abordamos la problemática de la web moderna. Si bien la aparición de las herramientas de programación basadas en IA permite que cualquier persona cree un sitio web, la tarea de publicarlo ante el mundo continúa siendo un ámbito monopolizado por las grandes plataformas y los proveedores de cloud. Portal es un proyecto que desacopla el hosting web de la creación de contenido y, al conectar los servicios locales de los individuos con el resto del mundo mediante relays con cifrado de extremo a extremo, restituye al individuo la potestad de publicar.

## Presentación de Portalite

Hoy anuncio [Portalite](https://github.com/gosuda/portalite). Portalite es un **cliente ultraligero de Portal y SDK en Go construido con dependencias mínimas**.

Si Portal representa la filosofía de «cómo transformar la web», Portalite constituye el adhesivo más delgado para incorporar dicha filosofía a las aplicaciones del desarrollador. Sin configuraciones complejas de cloud ni pipelines de despliegue, el desarrollador puede integrar ingress de Portal en su aplicación simplemente importando el SDK y añadiendo unas pocas líneas de código. En el instante en que la aplicación se ejecuta, el servidor que residía únicamente en entorno local se convierte en un servicio público accesible desde cualquier lugar de Internet.

## 1. Ingress público en dos líneas de código

Portalite es compatible con [`net.Listener`](https://pkg.go.dev/net#Listener), la interfaz estándar de Go. Basta con reemplazar el listener del web framework o del código de servidor existente para que funcione de inmediato.

```go
identity, err := portalite.GenerateIdentity("my-service")

listener, err := portalite.Expose(ctx, portalite.ExposeConfig{
    Relays:   portalite.DefaultRelays(),
    Identity: identity,
})

http.Serve(listener, handler)
```

- **Sin configuración (Zero-config):** No se requiere ningún tipo de port forwarding, IP fija ni reglas de entrada en el firewall.
- **Compatibilidad estándar:** Es 100 % compatible con todas las librerías de Go que emplean el estándar `net.Listener`, tales como `http.Server`, `grpc.Server`, Gin, Echo y Chi.

## 2. Aspecto clave: Multi-Relay Binding

Dado que la mayoría de las herramientas de tunneling dependen de un único endpoint, si el servidor relay falla, el servicio también se interrumpe. **Portalite opera conectándose simultáneamente a múltiples servidores relay.**

- **Aislamiento continuo de fallos (Failover):** Incluso si algunos de los múltiples relays dejan de responder o experimentan latencia de red, los relays restantes que permanecen activos continúan dirigiendo el tráfico a través del mismo listener virtual.
- **Eliminación del punto único de fallo (SPOF):** A menos que todas las sesiones de relay se desconecten simultáneamente, el bucle `Accept()` de la aplicación no se interrumpe.
- **Cifrado de extremo a extremo (E2EE):** El tráfico se retransmite de manera cifrada, por lo que el servidor relay no puede inspeccionar ni alterar los datos.
- **Reconexión automática y autorrecuperación (Self-Healing):** Incluso ante desconexiones temporales de red o reinicios del relay, la conexión se restablece renegociando automáticamente las sesiones y los tokens en segundo plano.

## 3. Uso inmediato con una sola línea de CLI

Si no utiliza código Go o requiere una prueba rápida, basta con proporcionar el número de puerto mediante la CLI.

```sh
$ go install gosuda.org/portalite/cmd/portalite@latest && portalite expose --name "my-service" 3000
URL https://my-service.rly.best
URL https://my-service.s-h.day

```

Inmediatamente después de ejecutar el comando, se emiten las URL de múltiples relays y el servicio queda accesible desde el exterior.

## 4. Funcionalidades ligeras pero potentes

- **Dependencias mínimas:** Al prescindir de dependencias de terceros, el binario resulta ligero y la compilación es rápida.
- **Compatibilidad con TLS y UDP:** Además de tráfico TLS como HTTP/gRPC, permite exponer con facilidad servicios UDP como servidores de juegos mediante backhaul de datagramas QUIC.

## Primeros pasos

- Repositorio en GitHub: [https://github.com/gosuda/portalite](https://github.com/gosuda/portalite)
- Paquete Go: `go get gosuda.org/portalite`