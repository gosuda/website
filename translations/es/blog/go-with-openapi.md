---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go y el ecosistema OpenAPI
description: Presenta las bibliotecas y estrategias disponibles al desarrollar API basadas en OpenAPI con el lenguaje Go.
language: es
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Introducción

Al desarrollar un servidor Production Backend con el lenguaje Go, uno de los primeros obstáculos con los que se encuentra la gran mayoría de los desarrolladores es el siguiente:

> ¿Cómo debo documentar la API...?

Al investigar brevemente al respecto, se advierte la conveniencia de redactar documentación conforme a la especificación OpenAPI y, de manera natural, se procede a buscar bibliotecas compatibles con OpenAPI. Sin embargo, incluso tras adoptar esta decisión, surge un problema posterior:

> Existen numerosas bibliotecas relacionadas con OpenAPI... ¿cuál debo utilizar?

El presente documento es una breve introducción a dichas bibliotecas, redactada para los principiantes en Go que se enfrentan a esta situación. Ha sido elaborado con base en la situación de finales de 2024; dado que el ecosistema del lenguaje evoluciona de manera constante, se recomienda consultarlo manteniendo siempre la atención puesta en las novedades más recientes.

### Estrategias de las bibliotecas frente a OpenAPI

Como probablemente ya sea de su conocimiento, OpenAPI es una especificación orientada a definir y documentar con claridad las REST API. Al definir los endpoints, las solicitudes y los formatos de respuesta de la API en formato YAML o JSON, resulta de gran ayuda no solo para los desarrolladores, sino también para automatizar la generación de código tanto en el frontend como en el backend, reduciendo así las repeticiones innecesarias y los pequeños errores humanos.

Con el fin de integrar de manera natural esta especificación OpenAPI en un proyecto, las bibliotecas del ecosistema de Go adoptan, en términos generales, las tres estrategias siguientes.

#### 1. Compilar comentarios de Go en un documento de especificación OpenAPI

Una de las dificultades al desarrollar una API conforme a OpenAPI radica en que el documento propiamente dicho y el código que lo implementa residen en archivos separados y en ubicaciones completamente distintas; por consiguiente, resulta más frecuente de lo que cabría esperar que se actualice el código sin actualizar la documentación, o viceversa.

A modo de ejemplo sencillo:

1. Se modifica la lógica de una API dentro del archivo `./internal/server/user.go`.
2. La documentación real se encuentra en `./openapi3.yaml`, y es posible omitir accidentalmente la modificación correspondiente.
3. Si se envía un Pull Request sin advertir esta discrepancia y se solicita la revisión de los colegas,
4. dado que los revisores tampoco observan cambios en `./openapi3.yaml`,
   puede producirse el inconveniente de que la especificación de la API permanezca inalterada mientras la implementación real sí ha sido modificada.

Redactar la documentación de la API en forma de comentarios de Go permite mitigar en cierta medida este problema. Puesto que el código y la documentación coexisten en un mismo lugar, al modificar el código es posible actualizar simultáneamente los comentarios. Existen herramientas que generan automáticamente documentos de especificación OpenAPI a partir de dichos comentarios.

Un proyecto representativo es [Swag](https://github.com/swaggo/swag). Swag analiza (parsing) los comentarios del código Go y genera un documento en formato OpenAPI 2. Su uso es sencillo: basta con redactar comentarios sobre la función controladora siguiendo el formato establecido por la biblioteca.

```go
// @Summary Crear usuario
// @Description Crea un nuevo usuario.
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

Una vez redactados los comentarios de esta manera, la CLI denominada Swag los analiza y genera el documento OpenAPI 2. Por lo general, este proceso se ejecuta dentro del flujo de CI, y el documento de especificación OpenAPI generado se despliega en el Git Repository, en el artefacto final de compilación o en un sistema externo de gestión de documentación de API para su uso en la colaboración con otros proyectos.

**Ventajas:**

- Dado que los comentarios se encuentran junto al código, **disminuye la probabilidad de que el código real y la documentación difieran.**
- Es posible realizar una **documentación sencilla y flexible** únicamente mediante comentarios, sin necesidad de herramientas adicionales ni configuraciones complejas.
- Puesto que los comentarios no afectan la lógica real de la API, resulta conveniente para **incorporar funcionalidades temporales que no se desea exponer en la documentación pública.**

**Desventajas:**

- Al incrementarse el número de líneas de comentarios, **puede verse afectada la legibilidad** de un mismo archivo de código.
- **Puede resultar difícil expresar** la totalidad de la especificación de la API **en forma de comentarios.**
- Dado que la documentación no impone restricciones sobre el código, **no es posible garantizar que el documento OpenAPI y la lógica real coincidan.**

## 2. Generar código Go a partir de un documento de especificación OpenAPI

También existe un enfoque en el cual la Single source of Truth (SSOT) no reside en el código Go, sino en la documentación. Consiste en definir primero la especificación OpenAPI y, a partir de su contenido, generar el código Go correspondiente. Puesto que la especificación de la API genera directamente el código, este método permite fomentar una cultura de desarrollo orientada al diseño previo de la API; asimismo, dado que la definición de la especificación constituye el punto de partida del flujo de desarrollo, ofrece la ventaja de prevenir de manera temprana situaciones en las que, una vez concluida la implementación, se detectan omisiones que obligan a modificar tanto la especificación como la totalidad del código.

Entre los proyectos representativos que adoptan este enfoque destacan [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) y [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Su uso es sencillo:

1. Se redacta un documento en formato yaml o json conforme a la especificación OpenAPI.
2. Se ejecuta la CLI.
3. Se genera el código stub en Go correspondiente.
4. A continuación, únicamente es necesario implementar la lógica detallada de cada API para que dicho stub la utilice.

El siguiente es un ejemplo del código generado por oapi-codegen:

```go
// StrictServerInterface representa todos los controladores del servidor.
type StrictServerInterface interface {
	// ...
	// Devuelve todas las mascotas
	// (GET /pets)
	FindPets(ctx context.Context, request FindPetsRequestObject) (FindPetsResponseObject, error)
	// ...
}
```

Tomando como base la interface anterior, el código generado por oapi-codegen se encarga de ejecutar el análisis y la Validation de los query parameters, header y body, e invocar el method adecuado declarado en dicha interface. El usuario solo debe proporcionar una implementación para esta interface con el fin de completar el trabajo necesario para la API.

**Ventajas:**

- Dado que **el desarrollo se lleva a cabo a partir de una especificación previa**, resulta ventajoso para **avanzar de manera paralela en el trabajo** cuando colaboran múltiples equipos.
- Debido a que el código correspondiente a las **tareas repetitivas y mecánicas** se **genera automáticamente**, **aumenta la eficiencia laboral** al tiempo que **se mantienen las ventajas para la depuración.**
- Resulta sencillo garantizar que **el estado de la documentación y el del código sean siempre coherentes.**

**Desventajas:**

- Si se carece de conocimientos previos sobre la especificación OpenAPI propiamente dicha, **existe una curva de aprendizaje inicial considerable.**
- Dado que la estructura del código que gestiona la API es generada automáticamente por el proyecto, **puede resultar complejo abordar casos que requieran personalización.**

> Comentario del autor.
> A fecha de octubre de 2024, el código Go generado por OpenAPI Generator impone no solo la lógica de la API, sino también la estructura completa del proyecto, presentando una arquitectura rígida que genera código inadecuado para incorporar las diversas funcionalidades requeridas en entornos reales de Production. A quienes opten por este enfoque, se les recomienda encarecidamente utilizar oapi-codegen. El autor emplea oapi-codegen + echo + StrictServerInterface.

## 3. Generar documentos de especificación OpenAPI a partir de código Go

Cuando decenas o cientos de personas desarrollan un mismo servidor, surge de manera inevitable el problema de la pérdida de uniformidad entre las distintas API individuales. Como ejemplo ilustrativo, si se declara la especificación de más de cien API Endpoints en un único archivo OpenAPI yaml, dicho archivo se convertirá en una entidad desproporcionada de más de diez mil líneas; al declarar nuevos API Endpoints, inevitablemente se empezará a duplicar modelos, omitir ciertos campos o introducir convenciones de nomenclatura de Path incoherentes, deteriorando así la uniformidad global de la API.

Para resolver este inconveniente, sería posible designar un Owner encargado de gestionar el archivo OpenAPI yaml o desarrollar un Linter que detecte anomalías de forma automática durante el proceso de CI; no obstante, también es posible definir un Domain-specific language (DSL) en lenguaje Go para imponer una uniformidad consistente en todas las API.

El proyecto más representativo que emplea esta técnica es Kubernetes (con una implementación propia sin bibliotecas externas), aunque también es posible experimentar con proyectos como [go-restful](https://github.com/emicklei/go-restful) o [goa](https://goa.design/). A continuación se presenta un ejemplo de uso de `goa`:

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

Al escribir código Go compilable de esta manera, se obtiene la ventaja de completar simultáneamente la implementación y la definición documental de la API `POST /users`.

**Ventajas:**

- Dado que todo se deriva del código, **resulta sencillo mantener la coherencia de la API en la totalidad del proyecto**.
- Al aprovechar el sistema de tipado fuerte de Go, es posible obtener una **especificación más precisa e inequívoca** que si se recurriera únicamente a la totalidad de las características de OpenAPI3.

**Desventajas:**

- Es necesario **aprender el DSL definido por cada framework**, y **puede resultar difícil su adopción en código existente.**
- Al tener que ajustarse estrictamente a las reglas propuestas por el framework, **puede reducirse la libertad y la flexibilidad.**

**Conclusión**

Cada método presenta ventajas y desventajas, por lo que resulta fundamental seleccionar el más adecuado según los requisitos del proyecto y las preferencias del equipo. Lo verdaderamente relevante en todo momento no es determinar qué enfoque es intrínsecamente superior, sino evaluar cuál constituye la solución más apropiada para la situación particular en la que uno se encuentra, con el propósito de elevar la productividad del desarrollo y disfrutar de una **salida laboral puntual** y un **satisfactorio equilibrio entre la vida personal y profesional**.

Aunque el presente artículo ha sido redactado con referencia a octubre de 2024, el ecosistema de Go y OpenAPI continúa evolucionando de forma sostenida; por ello, teniendo en cuenta el lapso transcurrido hasta el momento de la lectura, se recomienda realizar un seguimiento continuo del estado actual de cada biblioteca y proyecto, así como de la evolución de sus respectivas ventajas y desventajas.

Les deseo una feliz experiencia con Go~ 😘
