---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go and the OpenAPI Ecosystem
description: An introduction to libraries and strategies available when developing OpenAPI-based APIs in the Go language.
language: en
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Introduction

When developing a Production Backend server in the Go language, one of the very first difficulties encountered by nearly all developers is the following:

> How should API documentation be handled...?

Upon conducting a brief investigation into this matter, one comes to recognize that authoring documentation conforming to the OpenAPI specification is advantageous, and one naturally begins searching for libraries that integrate with OpenAPI. However, even after reaching this decision, a subsequent dilemma arises:

> There are so many OpenAPI-related libraries... which one should I use...?

This document is a concise introductory guide to these libraries, authored for Go beginners who are experiencing this situation. It was written as of late 2024; because the language ecosystem evolves continuously and fluidly, it is recommended to also monitor recent developments while referencing this material.

### Strategies Adopted by Libraries Toward OpenAPI

As you may already be aware, OpenAPI is a specification for clearly defining and documenting REST APIs. By defining API endpoints, requests, response formats, and related elements in YAML or JSON format, it provides substantial assistance not only to developers but also in automating frontend and backend code generation, thereby reducing meaningless repetition and minor human errors.

To integrate OpenAPI seamlessly into a project, libraries within the Go ecosystem broadly adopt the following three strategies.

#### 1. Assembling Go Comments into an OpenAPI Specification Document

One of the challenging aspects of developing APIs in accordance with OpenAPI is that the actual documentation and the code implementing that documentation reside in completely separate files and locations; consequently, situations in which the code is updated without updating the documentation, or the documentation is updated without updating the code, occur more frequently than one might expect.

To illustrate with a simple example:

1. The logic for an API is modified inside a file named `./internal/server/user.go`,
2. while the actual documentation resides in `./openapi3.yaml`, and the corresponding update may be inadvertently overlooked.
3. If a Pull Request is submitted without recognizing this discrepancy and is reviewed by colleagues,
4. because the reviewers likewise cannot see any changes to `./openapi3.yaml`,
   an unfortunate situation may occur in which the actual API implementation has changed while the API specification remains unchanged.

Authoring API documentation in the form of Go comments can alleviate this issue to some extent. Because the code and documentation are co-located in a single place, comments can be updated concurrently as the code is modified. Tools exist that automatically generate OpenAPI specification documents based on these comments.

A representative project is [Swag](https://github.com/swaggo/swag). Swag parses comments in Go code to generate documents in the OpenAPI 2 format. Its usage is straightforward: one simply writes comments above the handler function in accordance with the format prescribed by the library.

```go
// @Summary Create user
// @Description Creates a new user.
// @Tags Users
// @Accept json
// @Produce json
// @Param user body models.User true "User information"
// @Success 200 {object} models.User
// @Failure 400 {object} models.ErrorResponse
// @Router /users [post]
func CreateUser(c *gin.Context) {
    // ...
}
```

Once comments are written in this manner, the Swag CLI parses them and generates an OpenAPI 2 document. Typically, this process is executed during the CI pipeline, and the generated OpenAPI specification document is distributed to a Git Repository, the final build artifact, or a separate external API documentation management system to be utilized during collaboration with other projects.

**Advantages:**

- Because comments reside alongside the code, **the likelihood of divergence between the actual code and the documentation decreases.**
- Documentation can be performed **conveniently and flexibly** using comments alone, without separate tooling or complex configuration.
- Because comments do not affect the actual API logic, this approach is well suited for **adding temporary features that one is reluctant to expose in formal documentation.**

**Disadvantages:**

- As the number of comment lines grows, **the readability of a single code file may deteriorate.**
- It can be **difficult to express** every aspect of an API specification **in the form of comments.**
- Because the documentation does not enforce constraints upon the code, **there is no guarantee that the OpenAPI document matches the actual logic.**

## 2. Generating Go Code from an OpenAPI Specification Document

There also exists an approach that places the Single source of Truth (SSOT) in the documentation rather than in the Go code. Specifically, this involves defining the OpenAPI specification first and generating Go code based on the defined content. Because the API specification directly generates the code, it can culturally enforce an API-first design approach; moreover, because defining the API specification serves as the very first step in the development sequence, it offers the strength of preventing, at an early stage, the unfortunate scenario in which omissions are discovered only after development is complete and the entire codebase must be modified alongside changes to the API specification.

Representative projects adopting this approach include [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) and [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Usage is straightforward:

1. Author a YAML or JSON document conforming to the OpenAPI specification,
2. execute the CLI, and
3. the corresponding Go stub code is generated.
4. Thereafter, one need only implement the detailed logic for each individual API so that this stub can invoke it.

The following is an example of code generated by oapi-codegen.

```go
// StrictServerInterface represents all server handlers.
type StrictServerInterface interface {
	// ...
	// Returns all pets
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Through the interface above, the code generated by oapi-codegen performs logic such as parsing and Validation of query parameters, headers, and bodies, and then invokes the appropriate method declared on the interface. The user completes the necessary work for API implementation simply by implementing this interface.

**Advantages:**

- Because **the specification is produced first and development proceeds thereafter**, it is advantageous for **executing work in parallel** when multiple teams collaborate.
- Because the code for **repetitive manual labor** is **automatically generated**, **work efficiency increases** while remaining **conducive to debugging.**
- It is straightforward to guarantee that **the structure of the documentation and the code are always consistent.**

**Disadvantages:**

- If one is unfamiliar with the OpenAPI specification itself, **there is a moderate initial learning curve.**
- Because the structure of the code handling the API is automatically generated by the project, **responding to requirements for customization can be difficult.**

> Author's Comment.
> As of October 2024, the Go code generated by OpenAPI Generator enforces not only the API logic but also the entire project structure, resulting in a rigid project layout that produces code unsuitable for adding the diverse features required in an actual Production environment. Those who adopt this approach are strongly recommended to use oapi-codegen. The author uses oapi-codegen + echo + StrictServerInterface.

## 3. Generating an OpenAPI Specification Document from Go Code

When dozens or hundreds of individuals develop against the same server, an issue that inevitably arises is the erosion of uniformity across individual APIs. As an intuitive example, if specifications for more than 100 API Endpoints are declared in a single OpenAPI YAML file, that file becomes a monster exceeding 10,000 lines; as new API Endpoints are declared, overall API uniformity inevitably begins to break down through duplicate declarations of identical models, omissions of certain fields, or Path naming that fails to adhere to conventions.

To resolve these issues, one might designate a dedicated Owner to manage the OpenAPI YAML file or develop a Linter to catch violations automatically during the CI process; alternatively, one can define a Domain-specific language (DSL) in the Go language to enforce consistent uniformity across all APIs.

A representative project utilizing this technique is Kubernetes (built internally without a separate library), and one may also employ projects such as [go-restful](https://github.com/emicklei/go-restful) and [goa](https://goa.design/). The following is an example of using `goa`.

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

By writing compilable Go code in this manner, one gains the advantage of simultaneously completing both the implementation and the documentation definition for the `POST /users` API.

**Advantages:**

- Because everything originates from code, **it is easy to maintain API consistency across the entire project**.
- By leveraging Go's strong type system, one can obtain a **more accurate and unambiguous specification** than when utilizing every feature of OpenAPI 3.

**Disadvantages:**

- **One must learn the DSL defined by each framework**, and **applying it to existing code may be difficult.**
- Because one is compelled to follow the rules prescribed by the framework, **freedom and flexibility may be diminished.**

**In Conclusion**

Each approach has its own advantages and disadvantages, and it is important to select the suitable approach in accordance with the project's requirements and the team's preferences. What matters most at all times is not which method is inherently superior, but rather exercising sound value judgment to identify the solution best suited to one's current circumstances, maintaining high development productivity, and enjoying **prompt departures from work** and a **satisfying work-life balance**.

Although this article was written as of October 2024, the Go and OpenAPI ecosystem continues to evolve; accordingly, considering the interval between the time of writing and the time of reading, you are encouraged to continuously follow the latest developments of each library and project as well as their evolving advantages and disadvantages.

Wishing you a happy Go life~ 😘
