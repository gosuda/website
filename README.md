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
   ---
   ```

### 3. **Write your content in Markdown**

### 4. **Commit, Push, and Open a Pull Request**
   ```bash
   git add blog/my-new-post.md
   git commit -m "Add new blog post: my-new-post"
   git push origin my-branch
   ```

## Member pages

Each member maintains one profile file, and the site generator publishes a member index at `/members/` plus one stable page per member at `/members/<handle>/`. The page has Writing, Projects, and Talks sections. Other active site languages use the existing prefix, for example `/ko/members/<handle>/`; English, the default, has no prefix. Organization and project pages are unchanged.

### 1. Create your directory

Create exactly one directory per profile:

```text
root/members/<handle>/profile.json
```

`<handle>` is the public name in the URL and is derived from the directory name. Do not add a `handle` field to the JSON. Pick a handle you publish under, and keep it stable. The template below uses placeholders only: it is not a member profile, and no example identity should be committed as a real profile. Use your own public display name, not another person's name or identity.

### 2. Add your profile JSON

Minimal copyable record:

```json
{
  "name": "Your Display Name",
  "bio": "One or two sentences about your public work."
}
```

Fields:

| Field | Type | Notes |
| --- | --- | --- |
| `name` | string | Required public display name shown on your page and in the index. |
| `bio` | string | Short bio or positioning line. Prefer evidence of work over a long biography. |
| `avatar` | string | Optional image URL. |
| `links` | array of objects | External profiles and contacts. Each item is `{"label": string, "url": string}`. |
| `links[].label` | string | Link text, for example `GitHub`. |
| `links[].url` | string | Destination URL. See the URL rule below. |
| `projects` | array of objects | Selected projects you contributed to. Each item is `{"name": string, "url": string, "description": string, "role": string}`. |
| `talks` | array of objects | Talks, conference appearances, and workshops. Each item is `{"title": string, "event": string, "date": string, "url": string}`. The date is optional. When present, use `YYYY-MM-DD`. |
| `authors` | array of strings | Extra author aliases used to match your blog posts. See Writing below. |
| `translations` | object | Optional per-language copies keyed by language code, for example `"ko": {"name": "...", "bio": "..."}`. Each value is `{"name": string, "bio": string}`. |

URL rule: `avatar`, `links[].url`, `projects[].url`, and `talks[].url` must be HTTPS URLs or root-local URLs such as `/blog/my-post/`. `mailto:` is accepted only for contact entries in `links`. Other schemes are rejected.

Keep only selected projects and talks you can point to publicly. A link or entry you cannot provide yet should be omitted rather than filled with a placeholder URL.

### 3. Connect your writing

Do not copy your posts into your member directory. Writing is generated from existing posts in `root/blog/`, using the `author` frontmatter you already set when you publish a post.

A non-hidden post appears in your Writing section when its `author` value matches, case-insensitively and exactly, one of: your handle, `@<handle>`, your display `name`, a translated display name, or any string in your `authors` array. Add an alias to `authors` when you publish under a different byline. In each language variant, Writing links only to article pages that the generator actually emitted for that variant, falling back to the original article when a translated variant is unavailable.

### 4. Add translations only where you have them

`translations` is optional. Add an entry only for a language in which you want a different display name or bio, and key it with the same language code the site uses. When a language has no entry, the base `name` and `bio` are shown for that variant. A `translations` key must be one of the active site languages `en`, `ko`, `ja`, `zh`, `es`, `de`, `fr`, `pt`, `ru`, `da`, `pl` (`types.SupportedLanguages`); member pages are generated only for those languages (English unprefixed), so a legacy code such as `nl` must not be used as a profile translation key. All other profile fields are shared across languages, and the generated pages keep the existing canonical, `hreflang`, footer, and language-switcher behavior.

### 5. Propose and update your page by pull request

1. Fork or branch from the repository.
2. Add or edit only `root/members/<handle>/profile.json` for your own handle.
3. Run the local checks below and open a pull request.
4. Address review comments in the same pull request.

Later bio, link, project, talk, alias, and translation changes go through the same path: edit your own `profile.json` and open a follow-up pull request. Maintainers review member profiles like any other website contribution, and adding a member needs no member-specific page code.

Local validation, from the repository root:

```bash
go test -count=1 -run 'Member' .
```

This loads the real checked-in `root/members/*/profile.json` files through `types.LoadMembers`. The `-count=1` flag disables test result caching, so an edited profile is always rechecked. A failure reports the profile path and the error (for example, a missing name, an invalid URL, or a duplicate author claim), and the same test runs in the pull request gate Go test step. Fix any errors this check reports before opening the pull request.

Run the separate formatting check:

```bash
npm run format:check
```

---

[![Built with Depot](https://depot.dev/badges/built-with-depot.svg)](https://depot.dev?utm_source=gosuda)
