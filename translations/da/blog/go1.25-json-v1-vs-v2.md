---
id: 61f2009278a5f7366f79395da59447cf
author: lemonmint
title: Analyse af adfærdsændringer i Go 1.25 encoding/json/v2 og v1-kompatibilitetslaget
description: En sammenligning af case-sensitive matching, betydningsændringer for omitempty/omitzero, serialisering af nil slices og maps samt options i encoding/json/v2, der introduceres som en eksperimentel funktion (goexperiment.jsonv2) i Go 1.25.
language: da
date: 2025-06-20T05:38:20.100520237Z
path: /blog/posts/go-1-25-encoding-json-v1-vs-v2-z74a36b08
category: release
---

Version 2 (v2) af Go-pakken `encoding/json` er en ny implementering, der har til formål at udbedre flere mangler i den eksisterende v1 (manglende konsistens, uventet adfærd og ydeevneproblemer). Det er en eksperimentel funktion, som aktiveres via build tagget `goexperiment.jsonv2`.

Det væsentligste punkt er, at **når v2 aktiveres, fungerer v1 som et kompatibilitetslag oven på v2-implementeringen, der emulerer v1's adfærd**. Dette realiseres gennem funktionen `DefaultOptionsV1()` i filen `v2_v1.go`. Med andre ord stiller v2 options til rådighed, som fuldstændigt kan genskabe v1's adfærd, samtidig med at den præsenterer en strengere og mere forudsigelig ny standardadfærd.

De primære mål med v2 er følgende.

1. **Forbedret korrekthed og forudsigelighed**: Der anvendes som standard strengere regler (f.eks. case-sensitive matching og forbud mod duplikerede nøgler) for at reducere uventet adfærd.
2. **Forbedret ydeevne**: Parsing- og encoding-engine er redesignet med henblik på øget effektivitet.
3. **Øget fleksibilitet og kontrol**: Der introduceres et detaljeret options-system, så udviklere kan styre JSON-behandlingen med høj præcision.

---

## Væsentlige semantiske og adfærdsmæssige forskelle

Med udgangspunkt i filen `v2_test.go` er forskellene i adfærd mellem v1 og v2 sammenfattet punkt for punkt.

### 1. Feltnavnsmatching (case-sensitivity)

- **v1-adfærd**: Ved unmarshaling af JSON-objektmedlemmer til Go struct-felter foretages der **case-insensitive** matching. Både `"FirstName"` og `"firstname"` mappes til feltet `FirstName`.
- **v2-adfærd**: Som standard anvendes **case-sensitive** matching, så kun nøjagtigt matchende felter mappes.
- **Begrundelse for ændringen**: Case-insensitive matching kan give anledning til uventet adfærd og medføre forringet ydeevne ved håndtering af felter, der ikke matcher. v2 har valgt en tydeligere og mere forudsigelig adfærd som standard.
- **Relaterede options**: I v2 kan man eksplicit aktivere case-insensitive matching pr. felt ved hjælp af tag option `json:"...,case:ignore"`, eller anvende option `json.MatchCaseInsensitiveNames(true)` globalt.

### 2. Betydningsændring af tag option `omitempty`

- **v1-adfærd**: Felter udelades ud fra en Go-værdis "tomme (empty) tilstand". Med "tom tilstand" menes her `false`, `0`, `nil` pointers/interfaces samt arrays/slices/maps/strings med længde 0.
- **v2-adfærd**: Felter udelades ud fra den "tomme tilstand" for den indkodede JSON-værdi. Det vil sige, at feltet udelades, hvis det indkodes som `null`, `""`, `{}` eller `[]`.
- **Begrundelse for ændringen**: v1's definition er afhængig af Go's typesystem. v2 tager udgangspunkt i JSON's typesystem og giver derved en mere konsistent adfærd. For eksempel udelades værdien `false` af typen `bool` i v1, hvorimod `false` i v2 er en ikke-tom JSON-værdi og derfor ikke udelades. I v2 er option `omitzero` blevet tilføjet for at erstatte den adfærd, hvor `omitempty` i v1 blev anvendt på `0` eller `false`.
- **Relaterede options**: Hvis man ønsker samme adfærd som i v1 under v2, anvendes option `json.OmitEmptyWithLegacyDefinition(true)`.

### 3. Adfærdsændring for tag option `string`

- **v1-adfærd**: Anvendes på felter af numerisk, boolesk og string-type. Den pågældende værdi indkodes igen inde i en JSON-string (f.eks. `int(42)` -> `"42"`). Den anvendes ikke rekursivt på værdier inde i sammensatte typer (slices, maps osv.).
- **v2-adfærd**: **Anvendes udelukkende på numeriske typer** og anvendes rekursivt. Det vil sige, at også tal inde i en slice såsom `[]int` alle indkodes som JSON-strings.
- **Begrundelse for ændringen**: Det primære formål med option `string` er at repræsentere tal som strings for at forhindre præcisionstab ved 64-bit integers. v1's adfærd var begrænset og inkonsistent. v2 fokuserer på dette kerneformål og udvider adfærden rekursivt for at gøre den mere anvendelig.
- **Relaterede options**: Med option `json.StringifyWithLegacySemantics(true)` kan man efterligne v1's adfærd.

### 4. Marshaling af `nil` slices og maps

- **v1-adfærd**: `nil` slices og `nil` maps marshales som `null`.
- **v2-adfærd**: Som standard marshales `nil` slices som `[]` (tomt array) og `nil` maps som `{}` (tomt objekt).
- **Begrundelse for ændringen**: `nil` er en implementeringsdetalje i sproget Go, og det er uhensigtsmæssigt at eksponere dette i det sproguafhængige JSON-format. `[]` og `{}`, som repræsenterer tomme collections, er mere universelle repræsentationer.
- **Relaterede options**: I v2 kan man via options `json.FormatNilSliceAsNull(true)` eller `json.FormatNilMapAsNull(true)` marshale dem som `null`, ligesom i v1.

### 5. Unmarshaling af arrays

- **v1-adfærd**: Ved unmarshaling til et Go array (`[N]T`) udløses der ingen fejl, selvom længden af JSON-arrayet afviger fra længden af Go-arrayet. Hvis længden er kortere, udfyldes den resterende plads med zero values; hvis den er længere, kasseres de overskydende elementer.
- **v2-adfærd**: Længden af JSON-arrayet **skal stemme nøjagtigt overens** med længden af Go-arrayet. I modsat fald opstår der en fejl.
- **Begrundelse for ændringen**: I Go har et fixed-size array ofte en væsentlig betydning knyttet til sin længde. v1's adfærd kan forårsage tavst datatab. v2 øger korrektheden gennem strengere regler.
- **Relaterede options**: Med option `json.UnmarshalArrayFromAnyLength(true)` kan man efterligne v1's adfærd.

### 6. Håndtering af `time.Duration`

- **v1-adfærd**: `time.Duration` behandles internt som `int64` og indkodes som et JSON-tal i nanosekunder.
- **v2-adfærd**: Ved hjælp af metoden `time.Duration.String()` indkodes den som en JSON-string i et format såsom `"1h2m3s"`.
- **Begrundelse for ændringen**: Numeriske nanosekunder har ringe læsbarhed, og standardstringrepræsentationen for `time.Duration` er mere anvendelig.
- **Relaterede options**: Via tag option `json:",format:nano"` eller option `json.FormatTimeWithLegacySemantics(true)` kan man anvende v1's adfærd.

### 7. Håndtering af ugyldig UTF-8

- **v1-adfærd**: Hvis der under marshaling/unmarshaling forekommer ugyldige UTF-8 bytes i en string, **erstattes de lydløst** med Unicode replacement character (`\uFFFD`).
- **v2-adfærd**: Som standard **returneres en fejl**, når der påtræffes ugyldig UTF-8.
- **Begrundelse for ændringen**: Formålet er at forhindre tavs datakorruption og overholde en strengere JSON-standard (RFC 7493).
- **Relaterede options**: Med option `jsontext.AllowInvalidUTF8(true)` kan man efterligne v1's adfærd.

### 8. Håndtering af duplikerede objektmedlemsnavne

- **v1-adfærd**: Det er tilladt, at medlemmer med samme navn optræder duplikeret i et JSON-objekt. Værdien overskrives med den sidst forekommende værdi.
- **v2-adfærd**: Som standard **returneres en fejl**, hvis der findes duplikerede medlemsnavne.
- **Begrundelse for ændringen**: Standarden RFC 8259 definerer ikke adfærden for duplikerede navne, hvilket kan få forskellige implementeringer til at opføre sig uensartet. Dette kan være en kilde til sikkerhedssårbarheder. v2 afviser dem eksplicit for at øge korrektheden og sikkerheden.
- **Relaterede options**: Med option `jsontext.AllowDuplicateNames(true)` kan man efterligne v1's adfærd.

---

## Implementerings- og arkitekturforskelle

- **v1**: Er i høj grad afhængig af `decodeState` i `decode.go` og en manuelt skrevet state machine i `scanner.go`. Dette er en monolitisk struktur, hvor parsing-logik og semantisk analyse er tæt koblet.
- **v2**: Arkitekturen er mere modulær.
  - **`encoding/json/jsontext`**: Tilbyder en low-level, højtydende JSON-tokenizer (`Decoder`) og encoder (`Encoder`). Denne pakke fokuserer udelukkende på de syntaktiske aspekter af JSON.
  - **`encoding/json/v2`**: Bygger oven på `jsontext` og håndterer den semantiske konvertering mellem Go-typer og JSON-værdier.
  - Gennem denne opdeling adskilles den syntaktiske analyse fra den semantiske analyse, hvilket forbedrer kodens klarhed og ydeevne.

---

## Nye API'er og funktioner i v2

v2 tilbyder yderst fleksible kontrolmuligheder gennem systemet `json.Options`.

- **`json.Options`**: En samling af options, som ændrer marshaling/unmarshaling-adfærden.
- **`json.JoinOptions(...)`**: Fletter flere options sammen til én.
- **`WithMarshalers` / `WithUnmarshalers`**: En stærk funktion, der gør det muligt at injicere serialiserings-/deserialiseringslogik for specifikke typer uden at skulle implementere interfaces `Marshaler`/`Unmarshaler`. Dette er særligt nyttigt ved håndtering af typer fra eksterne pakker.
- **Nye options**: Forskellige former for adfærdsstyring, som ikke var mulige i v1, er nu tilgængelige, herunder `RejectUnknownMembers`, `Deterministic(false)` og `FormatNilSliceAsNull`.

---

## Konklusion

`encoding/json` v2 er en moderne implementering, som på baggrund af erfaringerne fra v1 i væsentlig grad forbedrer **korrekthed, ydeevne og fleksibilitet**. Selvom standardadfærden er blevet strengere, understøtter det gennemarbejdede `Options`-system fuldt ud al adfærd fra v1, så fordelene ved v2 kan indføres gradvist under bevarelse af kompatibiliteten med eksisterende kode.

- For **nye projekter** anbefales det at anvende v2 som standard.
- For **eksisterende projekter** kan man enten fortsætte med at bruge `jsonv1` eller anvende en strategi, hvor man migrerer til `jsonv2` og via `DefaultOptionsV1()` gradvist introducerer v2's strengere adfærd.