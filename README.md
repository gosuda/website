# Gosuda Website

[![Website](https://img.shields.io/badge/visit-gosuda.org-blue?style=flat-square)](https://gosuda.org)

This repository contains the source code for the Gosuda static website and blog. All content is written in Markdown and automatically processed through CI/CD for **translation and deployment**.

## 🖥️ Local Development

### Prerequisites
   - **golang** (1.27+)
   - **bun**
   - **LLM API Key** (for translation features)

### LLM API Configuration
```bash
# Google Vertex AI (default)
export LOCATION="us-central1"
export PROJECT_ID="your-gcp-project-id"

# Or Google AI Studio
export PROVIDER="aistudio"
export AI_STUDIO_API_KEY="your-key"

# Disable translation
export LLM_INIT="false"
```

### Build & Translate
   ```bash
   make build
   ```

### Start local server
   ```bash
   make run
   ```

## ✍️ Writing a new post

### 1. **Create a Markdown file in `/root/blog/`**  
   ```bash
   blog/my-new-post.md
   ```

### 2. **Add frontmatter metadata (at the top of the file)**  
   ```yaml
   ---
   author: <Your Name>
   title: <Post Title>
   category: opensource # opensource | go | members (optional, defaults to members)
   ---
   ```

### 3. **Write your content in Markdown**

### 4. **Commit, Push, and Open a Pull Request**
   ```bash
   git add blog/my-new-post.md
   git commit -m "Add new blog post: my-new-post"
   git push origin my-branch
   ```

## 👤 Member Spaces & Optional Profiles

Publishing any non-hidden post automatically creates a member space at `/members/<slug>` (and `/<lang>/members/<slug>` for active languages) and lists the author in the `/members/` directory.

To customize your bio, avatar, contact links, selected projects, talks, author aliases, or localized name/bio—or to create a member page before publishing your first post—add an optional profile file:

```text
root/members/<slug>/profile.json
```

`<slug>` must use lowercase ASCII letters, digits, and single hyphens (`[a-z0-9]+(?:-[a-z0-9]+)*`; `index` is reserved). Do not put a `slug` or `handle` property inside `profile.json`.

Minimal example:

```json
{
  "name": "Your Display Name",
  "bio": "One or two sentences about your public work."
}
```

Supported fields:

| Field | Type | Notes |
| --- | --- | --- |
| `name` | string | Required public display name. |
| `bio` | string | Optional short bio. |
| `avatar` | string | Optional `https://` or root-local `/...` image URL. |
| `links` | array | Optional `{"label": string, "url": string}` items (`https://`, root-local `/...`, or `mailto:`). |
| `projects` | array | Optional `{"name": string, "url": string, "description": string, "role": string}` items (`https://` or `/...`). |
| `talks` | array | Optional `{"title": string, "event": string, "date": "YYYY-MM-DD", "url": string}` items (`https://` or `/...`). |
| `authors` | array | Optional extra author aliases matched case-insensitively against post `author` frontmatter. |
| `translations` | object | Optional per-language `{"name": string, "bio": string}` overrides keyed by active `types.SupportedLanguages` (`en`, `ko`, `ja`, `zh`, `es`, `de`, `fr`, `pt`, `ru`, `da`, `pl`). |

Validate checked-in profiles locally with:

```bash
go test -count=1 -run 'Member' ./...
```

---

[![Built with Depot](https://depot.dev/badges/built-with-depot.svg)](https://depot.dev?utm_source=gosuda)
