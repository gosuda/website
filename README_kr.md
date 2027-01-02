# Gosuda 웹사이트

[![Website](https://img.shields.io/badge/visit-gosuda.org-blue?style=flat-square)](https://gosuda.org)

이 저장소는 Gosuda 정적 웹사이트와 블로그의 소스 코드를 포함하고 있습니다. 모든 콘텐츠는 Markdown으로 작성되며 CI/CD를 통해 **자동 번역 및 배포**됩니다.

## 🖥️ 로컬 개발

### 필수 요구사항
   - **golang** (1.27+)
   - **bun**
   - **LLM API 키** (번역 기능용)

### LLM API 설정
```bash
# Google Vertex AI (기본)
export LOCATION="us-central1"
export PROJECT_ID="your-gcp-project-id"

# 또는 Google AI Studio
export PROVIDER="aistudio"
export AI_STUDIO_API_KEY="your-key"

# 번역 비활성화
export LLM_INIT="false"
```

### 빌드 및 번역
   ```bash
   make build
   ```

### 로컬 서버 시작
   ```bash
   make run
   ```

## ✍️ 새 포스트 작성하기

### 1. **`/root/blog/`에 Markdown 파일 생성**  
   ```bash
   blog/my-new-post.md
   ```

### 2. **파일 상단에 프론트매터 메타데이터 추가**  
   ```yaml
   ---
   author: <작성자 이름>
   title: <포스트 제목>
   category: opensource # opensource | go | members (선택, 기본값은 members)
   ---
   ```

### 3. **Markdown으로 콘텐츠 작성**

### 4. **커밋, 푸시 및 Pull Request 생성**
   ```bash
   git add blog/my-new-post.md
   git commit -m "Add new blog post: my-new-post"
   git push origin my-branch
   ```

## 👤 멤버 공간 및 선택적 프로필 (`profile.json`)

글을 작성해 게시하면 별도 설정 없이도 `/members/<slug>`(다국어는 `/<lang>/members/<slug>`)에 멤버 페이지가 자동 생성되고 `/members/` 디렉터리에 등록됩니다.

자기소개(`bio`), 아바타, 외부 링크, 대표 프로젝트, 발표 이력, 추가 필명(`authors`), 다국어 이름·소개를 등록하거나 첫 게시글 작성 전에 멤버 프로필을 먼저 만들고 싶다면 아래 경로에 프로필 파일을 추가하세요.

```text
root/members/<slug>/profile.json
```

`<slug>`는 영문 소문자, 숫자, 단일 하이픈만 사용할 수 있으며(`index` 예약어 제외), JSON 내부에는 `slug`나 `handle` 필드를 넣지 않습니다.

```json
{
  "name": "표시할 이름",
  "bio": "진행 중인 작업에 대한 짧은 소개"
}
```

로컬 검증 명령:

```bash
go test -count=1 -run 'Member' ./...
```
