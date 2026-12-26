---
id: e10df2108115b462a5ac2a289080a901
author: iwanhae
title: Go a ekosystém OpenAPI
description: Představujeme knihovny a strategie, které lze použít při vývoji API založeného na OpenAPI v jazyce Go.
language: cs
date: 2024-10-18T06:07:43.092628696Z
path: /blog/posts/go-and-the-openapi-ecosystem-zd5a8e472
category: api
---

### Úvod

Při vývoji produkčního backendového serveru v jazyce Go se téměř každý vývojář nejdříve setká s jedním z následujících problémů.

> Jak mám dokumentovat API...?

Po krátkém hledání zjistíme, že je výhodné psát dokumentaci odpovídající specifikaci OpenAPI, a přirozeně začneme hledat knihovnu, která se s OpenAPI integruje. Jakmile se takto rozhodneme, narazíme však na další problém.

> Knihoven pro OpenAPI je mnoho... Kterou mám použít...?

Tento text je stručným úvodem do knihoven, který jsme připravili pro začínající uživatele jazyka Go, kteří se s touto situací setkali. Text byl napsán k stavu z konce roku 2024. Vzhledem k tomu, že se ekosystém jazyka neustále mění, doporučujeme jej používat jako orientační průvodce a zároveň sledovat aktuální vývoj.

### Strategie knihoven pro OpenAPI

Jak už pravděpodobně víte, OpenAPI je specifikace určená k jednoznačnému definování a dokumentování REST API. Umožňuje definovat koncové body API, formáty požadavků a odpovědí apod. ve formátu YAML nebo JSON, a to nejen pro vývojáře, ale také pro automatizaci generování kódu na straně frontendu i backendu, což výrazně pomáhá omezit zbytečné opakování práce a drobné lidské chyby.

Aby bylo možné specifikaci OpenAPI přirozeně začlenit do projektu, přistupují knihovny ekosystému Go zhruba k následujícím třem strategiím.

#### 1. Sestavení specifikace OpenAPI z komentářů v kódu Go

Při práci s API podle specifikace OpenAPI je obtížné, že skutečná dokumentace a kód, který ji implementuje, se nacházejí v samostatných souborech na zcela odlišných místech. Není proto neobvyklé, že kód je aktualizován, ale dokumentace nikoli, nebo naopak dokumentace je aktualizována, ale kód nikoli.

Jednoduchý příklad:

1. Upravíte logiku API v souboru `./internal/server/user.go`.
2. Skutečná dokumentace se nachází v souboru `./openapi3.yaml` a na tuto změnu můžete omylem zapomenout.
3. Pokud si této nesrovnalosti nevšimnete, odešlete Pull Request a vaši kolegové jej zkontrolují,
4. ale protože změny v `./openapi3.yaml` nebudou v revizi vidět, může nastat nežádoucí situace, kdy specifikace API zůstane beze změny, zatímco implementace API se změní.

Zapisujete-li dokumentaci API ve formě komentářů v kódu Go, lze tento problém do jisté míry vyřešit. Kód a dokumentace jsou na jednom místě, takže při úpravě kódu lze současně aktualizovat i komentáře. Existují nástroje, které na základě těchto komentářů automaticky generují specifikaci OpenAPI.

Reprezentativním projektem je [Swag](https://github.com/swaggo/swag). Swag analyzuje komentáře v kódu Go a generuje dokumentaci ve formátu OpenAPI 2. Použití je jednoduché: nad handler funkci stačí napsat komentáře ve formátu, který daná knihovna definuje.

```go
// @Summary 유저 생성
// @Description 새로운 유저를 생성합니다.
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

Když takto napíšete komentáře, nástroj CLI Swag je zpracuje a vygeneruje dokumentaci OpenAPI 2. Tento krok se obvykle provádí v rámci CI procesu a vygenerovaná specifikace OpenAPI se poté publikuje do Git repozitáře, do konečného buildu nebo do samostatného externího systému pro správu API dokumentace, odkud ji využívají ostatní projekty při spolupráci.

**Výhody:**

- Protože komentáře jsou součástí kódu, **je menší pravděpodobnost, že se skutečný kód a dokumentace rozejdou.**
- Dokumentaci lze psát **jednoduše a volně, bez dodatečných nástrojů nebo složité konfigurace**, pouze pomocí komentářů.
- Komentáře nemají vliv na skutečnou logiku API, takže se **dobře hodí pro přidávání dočasných funkcí, jejichž zveřejnění v dokumentaci je nežádoucí.**

**Nevýhody:**

- S rostoucím počtem řádků komentářů se může **snížit čitelnost jednotlivého zdrojového souboru.**
- **Vyjádřit všechny specifikace API pomocí komentářů může být obtížné.**
- Dokumentace nic nevynucuje na kódu, proto **nelze zaručit, že specifikace OpenAPI bude odpovídat skutečné logice.**

## 2. Generování kódu Go ze specifikace OpenAPI

Existuje také přístup, při kterém se Single Source of Truth (SSOT) nachází v dokumentu, nikoli v kódu Go. Specifikace OpenAPI se nejdříve definuje a na jejím základě se generuje kód Go. Protože specifikace API vytváří kód, lze z kulturního hlediska prosadit, aby se API nejdříve navrhovalo. Vzhledem k tomu, že definice specifikace je v procesu vývoje první, lze včas předejít situaci, kdy se nedostatky zjistí až po dokončení vývoje a je nutné upravit specifikaci API i celý kód.

Reprezentativními projekty, které tento přístup využívají, jsou [oapi-codegen](https://github.com/oapi-codegen/oapi-codegen) a [OpenAPI Generator](https://github.com/OpenAPITools/openapi-generator/tree/master/samples/server/petstore/go-echo-server). Použití je jednoduché:

1. Napíšete dokument YAML nebo JSON odpovídající specifikaci OpenAPI,
2. spustíte CLI,
3. vygeneruje se odpovídající kostra kódu (stub) v jazyce Go,
4. nyní stačí implementovat pouze podrobnou logiku jednotlivých API tak, aby ji stub mohl využít.

Následuje příklad kódu, který generuje oapi-codegen.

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

Kód vygenerovaný nástrojem oapi-codegen na základě tohoto rozhraní zajišťuje zpracování query parametrů, hlaviček a těla požadavku včetně validace a volá příslušnou metodu deklarovanou v rozhraní. Uživatel pak musí pouze implementovat strukturu, která toto rozhraní splňuje, a implementace API je tím hotová.

**Výhody:**

- **Protože nejdříve vzniká specifikace a teprve poté probíhá vývoj**, je výhodné **pracovat paralelně**, pokud na projektu spolupracuje více týmů.
- Kód pro opakující se a repetitivní práci se **generuje automaticky**, takže **produktivita roste** a zároveň **ladění zůstává snadné**.
- Je snadné **zaručit, že dokumentace a kód budou vždy shodné**.

**Nevýhody:**

- Pokud není člověk s specifikací OpenAPI obeznámen, může být **počáteční křivka učení poněkud strmá**.
- Protože kód pro práci s API se generuje automaticky podle projektu, **může být obtížné reagovat, pokud je nutná vlastní úprava.**

> Komentář autora.
> K říjnu 2024 kód Go generovaný nástrojem OpenAPI Generator vynucuje nejen logiku API, ale i celkovou strukturu projektu. Struktura je tuhá, a proto generuje kód, který je pro přidání různých funkcí potřebných v produkčním prostředí nevhodný. Těm, kteří se rozhodnou pro tento přístup, důrazně doporučujeme použít oapi-codegen. Autor používá kombinaci oapi-codegen + echo + StrictServerInterface.

## 3. Generování specifikace OpenAPI z kódu Go

Když na jednom serveru pracují desítky nebo stovky lidí, nevyhnutelně vzniká problém, že u jednotlivých API může dojít k narušení jednotnosti. Pokud bychom například všechny specifikace více než 100 koncových bodů API deklarovali v jediném souboru OpenAPI YAML, soubor by se stal obrovskou příšerou o více než deseti tisících řádcích. Při přidávání nových koncových bodů by pak nevyhnutelně docházelo k duplicitnímu deklarování stejných modelů, k vynechání některých polí nebo ke vzniku názvů cest, které neodpovídají konvencím. Celková jednotnost API by se tak začala narušovat.

Tyto problémy lze řešit tím, že určíte vlastníka souboru OpenAPI YAML nebo zavedete linter, který bude automaticky odhalovat nesrovnalosti v rámci CI procesu. Jednotnost všech API však lze vynutit také definováním Domain-specific language (DSL) přímo v jazyce Go.

Tuto techniku využívá například Kubernetes, který ji implementuje vlastními prostředky bez použití externí knihovny. Lze ji ale vyzkoušet také s projekty [go-restful](https://github.com/emicklei/go-restful) nebo [goa](https://goa.design/). Následuje příklad použití `goa`.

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

Pokud napíšete kód v Go, který lze zkompilovat, implementace API `POST /users` a její dokumentace jsou definovány současně, což je velká výhoda.

**Výhody:**

- Protože vše vychází z kódu, **je snadné zachovat jednotnost API v celém projektu**.
- Díky silnému typovému systému jazyka Go lze získat **přesnější specifikaci bez sporných míst**, než jakou poskytuje plné využití všech funkcí OpenAPI 3.

**Nevýhody:**

- **Je nutné naučit se DSL definované každým frameworkem**, a **použití na stávajícím kódu může být obtížné.**
- Protože je nutné důsledně dodržovat pravidla navržená frameworkem, **může být omezena volnost a flexibilita.**

**Závěrem**

Každý přístup má své výhody a nevýhody a je důležité zvolit ten, který odpovídá požadavkům projektu a preferencím týmu. Nejdůležitější však není to, který způsob je lepší obecně, ale to, jaké řešení je nejvhodnější pro vaši aktuální situaci. Je třeba zhodnotit, co přináší nejvyšší produktivitu, a díky tomu si užívat **včasný odchod z práce** a **spokojenou work-life balance**.

Text byl napsán k říjnu 2024, ale ekosystémy Go a OpenAPI se neustále vyvíjejí. Berte proto v úvahu čas, kdy čtete tento text, a průběžně sledujte aktuální vývoj jednotlivých knihoven a projektů, včetně změn jejich výhod a nevýhod.

Přejeme vám šťastný život s Go 😘
