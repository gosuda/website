---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go 与 OpenAPI 生态系统
description: 介绍在使用 Go 语言进行基于 OpenAPI 的 API 开发时可采用的库与策略。
language: zh
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### 引言

在使用 Go 语言开发 Production Backend 服务器时，几乎绝大多数开发者最先遭遇的难题之一便是如下问题：

> API 文档化，应当如何实现……？

针对此问题稍作检索，便会意识到依据 OpenAPI 规范编写文档大有裨益，进而自然地开始寻找与 OpenAPI 集成的库。然而，即便确立了这一方向，紧随其后的问题依然存在：

> OpenAPI 相关库为数众多，究竟应当选用哪一个……？

本文系面向正处此境遇的 Go 初学者所撰写的简要库介绍文章。本文基于 2024 年底的情况撰写，鉴于语言生态系统始终处于动态演进之中，建议读者在参考本文的同时，亦持续关注相关项目的最新动向。

### 各类库应对 OpenAPI 的策略

或许读者已有所了解，OpenAPI 乃是一种用于清晰定义并文档化 REST API 的规范。它通过 YAML 或 JSON 格式对 API 的端点、请求与响应格式等予以定义，不仅有助于开发者阅读，更能实现前端与后端代码的自动化生成，从而削减无意义的重复性工作，并显著减少微小的人为失误。

为使此类 OpenAPI 规范自然融入项目之中，Go 生态系统中的各库主要采取以下三种策略。

#### 1. 将 Go 注释组合为 OpenAPI 规范文档

遵循 OpenAPI 进行 API 开发时，较为棘手的问题之一在于：实际文档与其对应的实现代码分处于完全不同的独立文件之中，因此更新了代码却遗漏更新文档，或更新了文档却未同步更新代码的情形，远比预想中更为频繁。

谨举一简明之例：

1. 在名为 `./internal/server/user.go` 的文件中修改了关于 API 的逻辑，
2. 而实际文档位于 `./openapi3.yaml` 之中，此时极易因疏忽而遗漏对其进行的相应变更。
3. 若未能察觉此变更差异便发起 Pull Request 并交由同事审查，
4. 由于审查者亦无法察觉 `./openapi3.yaml` 的变更，
   便可能出现 API 规范维持原状而实际 API 实现已然改变的严重失误。

若以 Go 注释的形式编写 API 文档，可在一定程度上缓解上述问题。因代码与文档集中于同一处，故可在修改代码的同时同步更新注释。目前亦存在基于此类注释自动生成 OpenAPI 规范文档的工具。

最具代表性的项目为 [Swag](https://github.com/swaggo/swag)。Swag 通过解析 Go 代码中的注释，生成 OpenAPI 2 格式的文档。其使用方法十分简便，仅需在 handler 函数上方依照各库规定的格式编写注释即可。

```go
// @Summary 创建用户
// @Description 创建新用户。
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "유저 정보"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

按上述方式编写注释后，名为 Swag 的 CLI 工具便会解析这些注释并生成 OpenAPI 2 文档。通常此类操作在 CI 流程中执行，生成的 OpenAPI 规范文档会被部署至 Git Repository、最终构建产物或独立的外部 API 文档管理系统，以供与其他项目协作时使用。

**优点：**

- 由于注释与代码并存，**实际代码与文档形态发生偏离的可能性得以降低。**
- 无需借助额外工具或复杂配置，仅凭注释即可**简便且自由地完成文档化**。
- 由于注释不会影响实际的 API 逻辑，故非常适合**添加不便在文档中公开的临时功能**。

**缺点：**

- 随着注释行数不断增加，单个代码文件的**可读性可能会下降。**
- 以**注释的形式**可能**难以完整表达**全部 API 规范。
- 由于文档并不对代码施加约束，因此**无法保证 OpenAPI 文档与实际逻辑完全一致。**

## 2. 通过 OpenAPI 规范文档生成 Go 代码

亦存在将 Single source of Truth (SSOT) 置于文档而非 Go 代码之中的方法。即先定义 OpenAPI 规范，再基于所定义的内容生成 Go 代码。由于 API 规范直接决定代码的生成，因此在开发文化层面能够强制推行“API 设计先行”；同时，鉴于定义 API 规范位于开发流程之首，可及早避免在开发完成后才察觉疏漏，进而被迫在修改 API 规范的同时大幅改动整体代码的不利局面。

采用此方式的代表性项目包括 [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) 与 [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server)。其使用方法如下：

1. 依据 OpenAPI 规范编写 yaml 或 json 文档，
2. 执行 CLI 工具，
3. 即可生成与之对应的 Go stub 代码。
4. 此后，开发者仅需针对各个 API 编写供该 stub 调用的具体业务逻辑即可。

以下为 oapi-codegen 所生成代码的示例：

```go
// StrictServerInterface 表示所有服务器 handler。
type StrictServerInterface interface {
	// ...
	// 返回所有宠物
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

以上述 interface 为媒介，oapi-codegen 生成的代码负责执行 query parameters、header、body 的解析及 Validation 等逻辑，并调用 interface 中所声明的相应 method。使用者仅需实现该 interface 即可完成 API 实现所需的全部工作。

**优点：**

- 由于**先确立规范再开展开发**，在多团队协作场景下，有利于**并行推进各项工作**。
- 此前依赖**重复性人工劳动**编写的部分代码得以**自动生成**，在**提升工作效率**的同时，**依然便于调试**。
- 易于确保**文档与代码的形态始终保持一致**。

**缺点：**

- 若对 OpenAPI 规范本身尚不熟悉，则存在**一定的初期学习曲线**。
- 由于负责处理 API 的代码形态由工具自动生成，当**需要进行定制化扩展时，可能难以灵活应对。**

> 作者按：
> 截至 2024 年 10 月，OpenAPI Generator 生成的 Go 代码不仅规定了 API 逻辑，还强制限定了整个项目的形态，致使项目结构过于僵化，不适合在需要各类功能的实际 Production 环境中使用。若拟采用此策略，笔者强烈建议选用 oapi-codegen。笔者目前采用的是 oapi-codege + echo + StrictServerInterface 的组合。

## 3. 通过 Go 代码生成 OpenAPI 规范文档

当数十乃至数百名开发者共同围绕同一服务器进行开发时，不可避免地会出现各个 API 之间缺乏统一性的问题。举一直观之例：若将超过 100 个 API Endpoint 的规范声明于同一份 OpenAPI yaml 文件中，该文件便会膨胀为逾万行的庞然大物；在声明新的 API Endpoint 时，势必会衍生出重复定义相同模型、遗漏若干字段或出现不符合约定的 Path 命名等问题，从而破坏整体 API 的一致性。

为解决此类问题，固然可以指定专人作为 Owner 来管理 OpenAPI yaml，或开发 Linter 以在 CI 流程中自动检测异常；但亦可通过 Go 语言定义 Domain-specific language (DSL)，从根本上强制确保所有 API 保持统一与规范。

采用此类技术的代表性项目为 Kubernetes（其未依赖外部库而是自行构建），此外读者亦可使用 [go-restful](https://github.com/emicklei/go-restful)、[goa](https://goa.design/) 等项目进行实践。以下为 `goa` 的使用示例：

```go
var _ = Service("user", func() {
    Method("create", func() {
        Payload(UserPayload)
        Result(User)
        HTTP(func() {
            POST("/users")
            Response(StatusOK)
        })
    })
})
```

如上编写可编译的 Go 代码，即可获得同时完成 `POST /users` API 实现与文档定义的显著优势。

**优点：**

- 由于一切均源自代码，故**易于在整个项目范围内维护 API 的一致性**。
- 借助 Go 的强类型系统，相比于使用 OpenAPI3 的全部特性，可获得**更为精确且无歧义的规范**。

**缺点：**

- **需要学习各框架所定义的 DSL**，且**可能难以应用于既有代码库。**
- 因须强制遵循框架既定的规则，故**自由度与灵活性可能有所受限。**

**结语**

上述每种方法各有利弊，关键在于结合项目需求与团队偏好选用最为契合的方案。任何时候，最为重要的并非争论何种方式本身最为优越，而是针对自身所处境遇作出价值判断，选取最适合的解决方案以提升开发生产力，从而尽早结束工作并享有令人满意的工作与生活平衡。

尽管本文撰写于 2024 年 10 月，但 Go 与 OpenAPI 生态系统仍在持续演进之中。请读者充分考量阅读时点与撰写时点之间的时间跨度，持续跟进各个库与项目的最新动态，以及其优缺点所发生的相应变化。

祝各位拥有愉快的 Go 开发体验。😘
