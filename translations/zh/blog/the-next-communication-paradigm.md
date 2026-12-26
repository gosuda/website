---
id: 6b68cc1a848afe9fa2bfe0934a415fbc
author: yoonhyunwoo
title: Shannon 信道容量极限与基于 AI 的 Semantic Communication 架构
description: 剖析 Shannon-Hartley 定理的物理信道容量极限，并介绍通过共享知识库与 semantic encoder/decoder 以语义单位替代比特单位压缩传输数据的 Semantic Communication。
language: zh
date: 2025-11-14T04:45:47.88369259Z
path: /blog/posts/the-next-communication-paradigm-led-by-ai-based-semantic-communication-zc1496ec7
category: ai
---

## Shannon 定律

当今的通信技术是在 Shannon 定律（Shannon's Law）的基础上发展起来的。该理论用于测算网络通信的极限，而行业内的诸多探索均旨在提高下文所述公式中的信道容量上限。例如 MIMO（Multiple Input Multiple Output）等技术，便是基于 Shannon 理论、力求获取更高信道容量的具体实践。

Shannon 定律通过以下公式来计算信道容量：

![equation](/assets/images/the-next-communication-paradigm/equation.png)

上述变量分别代表**信道容量（Channel Capacity）**、**带宽（Bandwidth）**以及**信噪比（Signal-to-Noise Ratio）**。
用通俗的语言来表述：**最大通信速率（C）**等于系统可用的物理频率资源总量（B），乘以在特定信号质量（S/N）下每 1Hz 资源所能承载比特数的**效率（log₂(1 + S/N)）**。

自该信道容量计算定律问世以来，通信业界便倾注全力提升信道容量。在过去约 70 余年间，通信领域的绝大多数创新均围绕信道容量的改进而展开。

然而，时至今日，计算处理资源已取得了长足的进步。通信内容也从早期的文本传输发展到了如今的空间向量传输。若要将如此庞大的数据逐一拆分并可靠传输，已开始显现出明显的局限性。例如，自动驾驶汽车每天产生的数据量可达数 TB，现有的通信网络几乎难以承受。若仅仅依靠铺设更多线缆、增设更多天线来解决这一问题，势必将触及经济与物理上的极限。

因此，学术界与工业界开始研究一种全新的范式：跳脱出精准传输全部比特的既有框架，通过在通信节点间引入智能，仅谋求传输上下文（context）。（*该概念本身在数十年前便已提出。）这一转变正是源于近期智能模型的强力演进，以及对海量数据通信日益增长的需求。

这种旨在传递“意义”的通信方式，被称为 Semantic Communication。

## Semantic Communication

与以往传输完整数据的做法不同，Semantic Communication 的目标是仅传输数据中所蕴含的核心意义，即**上下文（context）**。

这一问题早在 Shannon 与 Weaver 的通信模型中便已提出，他们将通信的成熟度划分为三个层级：

1. 技术层问题：Symbol 能够被多准确地传输？（此乃 Shannon 理论的核心领域。）
2. 语义层问题：所传输的 Symbol 能够多准确地传达预期的“意义”？
3. 有效性问题：所传达的意义能够多有效地影响接收方的行为？

迄今为止，通信技术的发展已基本解决了技术层问题；如今，它正致力于应对语义层与有效性层面的挑战。

在阐述成熟度第 1 层级与第 2、3 层级（Semantic Communication）之间的差异时，通常会引用“着火的房屋”这一经典示例。

假设有一栋房屋正在起火。

在现有的通信范式中，这一场景会被逐一数字化，并以照片的形式完整传输。

而在 Semantic Communication 中，系统不会发送诸如“窗户冒出黑烟并可见明火”的全部细节数据，而是仅传递“发生火灾，需立即出动”这一核心“意义”。这种方式果断剔除了冗余信息，其核心目的在于促使接收方采取特定行动（出动救援）。

若通信双方同属消防领域并共享同一 Knowledge Base，这一机制便可大幅削减掌握事态所需的传输数据量。

尽管 Semantic Communication 是一种通信范式，但其核心的 encoding/decoding 逻辑却运行在应用层之上。发送端通过 semantic encoder 将原始数据转换为语义数据，接收端则借助 semantic decoder 将其加工为后端系统可用的形式。二者可被视为共享同一 Knowledge Base 的推理模型等形态，由此无需传输海量数据即可完成语义层面的交互。

显而易见，这一切均建立在现有通信范式高度成熟的基础之上。通信系统首先必须在技术层面确保 Symbol 能够被准确传输，而这一成熟度层级业已达成。如今，主要课题已演变为如何让传输的 Symbol 更好地传递并解读信息的语义，相关研究才刚刚起步。

然而，这种基于语义上下文的通信体系与传统的语法通信体系不同：由于其**可靠性（reliability）**高度依赖 AI 等技术，极有可能引发严重问题。即便通信双方拥有相同的 Knowledge Base，模型的黑盒特性仍可能导致截然不同的解读结果。

## 结语

业界普遍宣称 6G（第六代）移动通信将引入此类 Semantic Communication，构建智能化互联网体系。然而，对于一个运行在应用层之上的范式为何会成为移动通信运营商的研究课题，我仍存有疑问。在我的直觉中，运营商的职责在于保障技术层面的第 1 层级成熟度，即确保 Symbol 与比特的准确传输；而当 Semantic Communication 开始运作时，便已踏入了应用程序的范畴。

另一方面，在以可靠性为根本基石的通信技术领域，这究竟能否形成一种真正的新范式，同样值得商榷。我个人亦对此抱持审慎态度，甚至略显悲观。

尽管如此，我依然撰写了此文，盖因移动通信的下一代范式正呈现出颇为有趣的演进态势。随着 Project Kuiper、Starlink 等项目的涌现，借助卫星互联网扩展信道容量已基本成为既定事实；而业界试图以全新路径突破 Shannon 定律束缚的尝试，亦确实令人耳目一新。
