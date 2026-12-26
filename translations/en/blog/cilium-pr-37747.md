---
id: 6e28268047a6c8b9541a0722fb48611e
author: iwanhae
title: 'A Cilium Story: Remarkable Network Stability Improvements Achieved Through a Small Code Change'
description: An in-depth examination of how a single small code change in the Cilium project drastically improved the stability of LRU-based NAT connection management.
language: en
date: 2025-04-10T06:07:43.092628696Z
path: /blog/posts/cilium-story-small-but-effective-improvement-zd5a8e472
category: network
---

## Introduction

Not long ago, I had the opportunity to observe a PR submitted to the Cilium project by a former colleague.

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Excluding the test code, the extent of the modification itself is quite small, amounting to the addition of a single `if` statement block. However, the impact brought about by this modification is enormous, and personally I found it fascinating that a single simple idea can make such an extraordinarily significant contribution to system stability; therefore, I intend to present this story so that even individuals without specialized knowledge in the networking domain can easily comprehend this case.

## Background Knowledge

If there is an essential item for modern individuals that is just as important as the smartphone, it is arguably the Wi-Fi router. A Wi-Fi router performs communication with devices via the communication standard known as Wi-Fi and fulfills the role of sharing the public IP address it possesses so that multiple devices can utilize it. The technical particularity that arises here is: how does it "share" it?

The technology employed here is precisely Network Address Translation (NAT). Based on the fact that TCP or UDP communication is composed of a combination of an IP address and port information, NAT is a technology that enables communication with the external network by mapping internal communication conducted via a `private IP:Port` to a currently unused `public IP:Port`.

### NAT

When an internal device attempts to access the external internet, a NAT device translates the combination of that device's private IP address and port number into its own public IP address and an arbitrary unused port number. This translation information is recorded in a location inside the NAT device called a NAT table.

For example, let us suppose that a smartphone inside a home (private IP: `a.a.a.a`, port: 50000) attempts to access a web server (public IP: `c.c.c.c`, port: 80).

```
Smartphone (a.a.a.a:50000) ==> Router (b.b.b.b) ==> Web server (c.c.c.c:80)
```

Upon receiving the request from the smartphone, the router will observe the following TCP Packet.

```
# TCP packet received by the router, Smartphone => Router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| a.a.a.a | 50000    | c.c.c.c | 80       |
```

If this packet were sent as-is to the web server (`c.c.c.c`), the response would not return to the smartphone (`a.a.a.a`) possessing a private IP address; therefore, the router first locates an arbitrary port not currently involved in communication (for example: 60000) and records it in its internal NAT table.

```
# Internal NAT table of the router
| local ip  | local port | global ip  | global port |
-----------------------------------------------------
| a.a.a.a   | 50000      | b.b.b.b    | 60000       |
```

After recording the new entry in the NAT table, the router modifies the source IP address and port number of the TCP packet received from the smartphone to its own public IP address (`b.b.b.b`) and the newly allocated port number (60000), and transmits it to the web server.

```
# TCP packet sent by the router, Router => Web server
# Performs SNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| b.b.b.b | 60000    | c.c.c.c | 80       |
```

Now the web server (`c.c.c.c`) recognizes the request as originating from port 60000 of the router (`b.b.b.b`) and sends the response packet to the router as follows.

```
# TCP packet received by the router, Web server => Router
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | b.b.b.b | 60000    |
```

When the router receives this response packet, it locates the original private IP address (`a.a.a.a`) and port number (50000) corresponding to the destination IP address (`b.b.b.b`) and port number (60000) in the NAT table, and modifies the packet's destination to the smartphone.

```
# TCP packet sent by the router, Router => Smartphone
# Performs DNAT
| src ip  | src port | dst ip  | dst port |
-------------------------------------------
| c.c.c.c | 80       | a.a.a.a | 50000    |
```

Through this process, the smartphone perceives the communication as though it were directly communicating with the web server using a public IP address of its own. Thanks to NAT, multiple internal devices become capable of simultaneously utilizing the internet through a single public IP address.

### Kubernetes

Kubernetes possesses one of the most sophisticated yet complex network architectures among technologies introduced in recent years. Naturally, the aforementioned NAT is also utilized in various places. Two representative cases are as follows.

#### When Communicating Outside the Cluster from Inside a Pod

Pods inside a Kubernetes cluster are generally assigned private IP addresses that are routable only within the cluster network. Therefore, in order for a Pod to communicate with the external internet, NAT is required for traffic exiting the cluster. In this case, NAT is primarily performed on the Kubernetes node (each server in the cluster) on which the corresponding Pod is executing. When a Pod transmits a packet destined for the outside, that packet is first forwarded to the node to which the Pod belongs. The node changes the packet's source IP address (the Pod's private IP) to its own public IP address, modifies the source port appropriately, and forwards it externally. This process is similar to the NAT process previously explained using the Wi-Fi router.

For example, assuming a Pod inside a Kubernetes cluster (`10.0.1.10`, port: 40000) accesses an external API server (`203.0.113.45`, port: 443), the Kubernetes node receives the following packet from the Pod,

```
# TCP packet received by the node, Pod => Node
| src ip    | src port | dst ip        | dst port |
---------------------------------------------------
| 10.0.1.10 | 40000    | 203.0.113.45  | 443      |
```

and after recording the following information,

```
# Internal NAT table of the node (example)
| local ip    | local port | global ip     | global port |
---------------------------------------------------------
| 10.0.1.10   | 40000      | 192.168.1.5   | 50000       |
```

it performs SNAT as follows and transmits the packet externally.

```
# TCP packet sent by the node, Node => API server
# Performs SNAT
| src ip      | src port | dst ip        | dst port |
-----------------------------------------------------
| 192.168.1.5 | 50000    | 203.0.113.45  | 443      |
```

The subsequent process follows the same sequence as the smartphone router case presented earlier.

#### When Communicating with a Pod from Outside the Cluster via NodePort

One method of exposing a Service externally in Kubernetes is utilizing a NodePort Service. A NodePort Service opens a specific port (NodePort) on all nodes within the cluster and forwards traffic arriving at this port to the Pods belonging to the Service. External users can access the Service via the IP address of a cluster node and the NodePort.

At this point, NAT plays an important role, and in particular, **DNAT (Destination NAT)** and **SNAT (Source NAT)** occur **simultaneously**. When traffic enters a specific node's NodePort from the outside, the Kubernetes network must ultimately deliver this traffic to a Pod providing the corresponding Service. During this process, DNAT occurs first, changing the packet's destination IP address and port number to the IP address and port number of the Pod.

For example, suppose an external user outside the cluster (`203.0.113.10`, port: 30000) accesses a Service through the NodePort (`30001`) of a node (`192.168.1.5`) in the Kubernetes cluster. Assume that internally this Service points to a Pod with IP address `10.0.2.15` and port `8080`.

```
External user (203.0.113.10:30000) ==> Kubernetes node (external:192.168.1.5:30001 / internal: 10.0.1.1:42132) ==> Kubernetes Pod (10.0.2.15:8080)
```

Here, the Kubernetes node possesses both the externally accessible node IP address 192.168.1.5 and the IP address 10.0.1.1 valid within the internal Kubernetes network. (Policies related to this vary depending on the type of CNI used, but this article proceeds with the explanation based on Cilium.)

When the external user's request arrives at the node, the node must forward it to the Pod that will process this request. At this time, the node applies the following DNAT rule to modify the destination IP address and port number of the packet.

```
# TCP packet the node is preparing to send to the Pod
# After applying DNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 203.0.113.10 | 30000    | 10.0.2.15 | 8080    |
```

The crucial point here is that when the Pod sends a response to this request, the source IP address becomes its own IP address (`10.0.2.15`) and the destination IP address becomes the IP address of the external user who sent the request (`203.0.113.10`). In such a case, the external user receives a response from a nonexistent IP address to which they never made a request, and simply executes DROP on that packet. Therefore, when forwarding the packet, the Kubernetes node additionally performs **SNAT** to change the packet's source IP address to the node's IP address (192.168.1.5 or the internal network IP 10.0.1.1; in this case, proceeding with 10.0.1.1).

```
# TCP packet the node is preparing to send to the Pod
# After applying DNAT, SNAT
| src ip       | src port | dst ip    | dst port |
---------------------------------------------------
| 10.0.1.1     | 40021    | 10.0.2.15 | 8080     |
```

Now, the Pod that received this packet sends its response back to the node that originally received the request via NodePort, and the node inversely applies the identical DNAT and SNAT procedures to return the information to the external user. Throughout this process, each node will store the following information.

```
# Internal DNAT table of the node
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 192.168.1.5     | 30001         | 10.0.2.15       | 8080             |

# Internal SNAT table of the node
| original ip     | original port | destination ip  | destination port |
------------------------------------------------------------------------
| 203.0.113.10    | 30000         | 10.0.1.1        | 42132            |
```

## Main Body

Generally, on Linux, such NAT processes are managed and operated by a subsystem called conntrack through iptables. In practice, other CNI projects such as flannel or calico utilize this mechanism to handle the problems described above. However, the issue is that Cilium, by employing a technology called eBPF, completely bypasses this traditional Linux network stack. 🤣

![https://cilium.io/blog/2021/05/11/cni-benchmark/](https://cilium.io/static/7b77faac1700b51b5612abb7ec0c8f40/0bb32/ebpf_hostrouting.png)

As a result, among the tasks previously performed by the existing Linux network stack in the diagram above, Cilium adopted the path of directly implementing only those functions required in Kubernetes scenarios. Accordingly, with respect to the aforementioned SNAT process, Cilium directly manages the SNAT table in the form of an LRU Hash Map (BPF_MAP_TYPE_LRU_HASH).

```
# Cilium SNAT table
# !Example for ease of explanation. Actual definition: https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L149-L166
| src ip     | src port | dst ip  | dst port | protocol, conntrack, and other metadata
----------------------------------------------
|            |          |         |          |
```

Moreover, as it is a Hash Table, a key value exists for rapid lookup, utilizing the [combination of `src ip`, `src port`, `dst ip`, and `dst port` as the key](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/common.h#L909-L922).

### Problem Recognition

#### Phenomenon 1: Lookup

Consequently, one problem arises: in order to verify whether a packet traversing eBPF requires SNAT or DNAT processing, a lookup must be performed in the aforementioned Hash Table; however, as observed earlier, two types of packets exist in the SNAT process: 1. packets exiting from the inside to the outside, and 2. packets entering from the outside to the inside in response. While both packets require translation for the NAT process, they are characterized by having their src ip/port and dst ip/port values swapped.

Therefore, for rapid lookup, it is necessary either to insert an additional value into the Hash Table using the swapped src and dst values as the key, or to perform two lookups on the same Hash Table for every packet, even packets unrelated to SNAT. Naturally, for superior performance, Cilium adopted the method of inserting the same data twice under the [name RevSNAT](https://github.com/cilium/cilium/blob/v1.18.0-pre.1/bpf/lib/nat.h#L243-L254).

#### Phenomenon 2: LRU

Independently of the above problem, infinite resources cannot exist on any hardware, and particularly in a situation where dynamic data structures cannot be used because the logic resides at the hardware level demanding high performance, it is necessary to evict existing data when resources become scarce. Cilium addressed this by employing the LRU Hash Map, a fundamental data structure provided natively by Linux.

#### Phenomenon 1 + Phenomenon 2 = Connection Loss

https://github.com/cilium/cilium/issues/31643

In other words, for a single SNATed TCP (or UDP) connection, under circumstances where:

1. the same data is recorded twice in a single Hash Table for outgoing and incoming packets, and
2. either piece of data may be lost at any time in accordance with the LRU logic,

if even one of the NAT records (hereafter referred to as an entry) for either outgoing or incoming packets disappears due to LRU eviction, NAT cannot be executed properly, which can lead to the loss of the entire connection.

### Resolution

It is at this juncture that the following previously mentioned PRs enter the picture.

[bpf:nat: restore a NAT entry if its REV NAT is not found](https://github.com/cilium/cilium/pull/35304)

[bpf:nat: Restore ORG NAT entry if it's not found](https://github.com/cilium/cilium/pull/37747)

Previously, when a packet traversed eBPF, a lookup was attempted in the SNAT table by constructing a key from the combination of src ip, src port, dst ip, and dst port. If the key did not exist, new NAT information was generated according to SNAT rules and recorded in the table. In the case of a new connection, this leads to normal communication; however, if the key was unintentionally removed by LRU eviction, NAT would be performed anew using a port different from the one utilized in the existing communication, causing the receiving side to reject reception and terminate the connection with an RST packet.

The approach taken by the aforementioned PRs is straightforward.

> Whenever a packet is observed in either direction, refresh the entry for its reverse direction as well.

When communication is observed in either direction, both entries are refreshed, moving them further away from eviction priority targets under the LRU logic, thereby reducing the likelihood of a scenario in which only one side's entry is deleted and the entire communication collapses.

Although this may appear to be a very simple approach and an uncomplicated idea, through this methodology it became possible to effectively resolve the problem of connections dropping due to premature expiration of NAT information for response packets, significantly enhancing system stability. Furthermore, it can be described as a crucial improvement that achieved the following results in terms of network stability.

![benchmark](/assets/images/cilium-pr-37747/benchmark.png)

## Conclusion

I believe this PR is an exemplary case demonstrating, beginning from foundational computer science knowledge regarding how NAT operates, how substantial a transformation a single simple idea can bring about even within complex systems.

Ah, of course, I did not directly present the details of the complex system in this article. However, in order to properly comprehend this PR, I pleaded with `DeepSeek V3 0324` for nearly three hours, even adding the word `Please`, and as a result I managed to obtain +1 knowledge of Cilium along with the following diagram. 😇

![diagram](/assets/images/cilium-pr-37747/diagram.svg)

And having felt an ominous premonition while reading the issues and PRs that the issue might have occurred because of something I previously created, I am writing this article as a form of psychological compensation.

## Postscript - 1

As an aside, there exists a highly effective workaround for this issue. Since the root cause of the issue is insufficient space in the NAT table, one can simply increase the size of the NAT table. :-D

In a situation where someone else encountering the same issue might have simply increased the NAT table size and fled without even filing an issue, I was deeply impressed by and respect the passion of [gyutaeb](https://github.com/gyutaeb), who thoroughly analyzed and understood the problem, and even contributed to the Cilium ecosystem accompanied by objective supporting data, despite it not being an issue directly connected to himself.

That was the motivation behind my decision to write this article.

## Postscript - 2

This story is, in fact, not a topic directly suited to Gosuda, which specializes in the Go language. However, because the Go language and the cloud ecosystem are closely interconnected and contributors to Cilium possess a fair degree of proficiency in Go, I brought to Gosuda content that could have been posted on a personal blog.

Since there was permission from one of the administrators (myself), I believe it is probably acceptable.

If you believe it is unacceptable, please hurry and save it as a PDF, as there is no telling when it might be deleted. ;)

## Postscript - 3

In writing this article, I received substantial assistance from Cline and Llama 4 Maveric. Although I initiated the analysis with Gemini and pleaded with DeepSeek, the actual help came from Llama 4. Llama 4 is great. Be sure to try it.
