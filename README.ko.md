# Claude Router (클로드 라우터)

[![Go Version](https://img.shields.io/badge/go-1.25-blue)](https://golang.org)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

> 가중치 기반 프로바이더 선택, 티어 기반 라우팅, 동시성 제어를 지원하는 지능형 LLM 요청 라우터

Claude Router는 Claude Code와 여러 AI 프로바이더(Anthropic, GLM, Kimi) 사이에 위치하는 HTTP 프록시입니다. 작업 유형과 모델 티어(haiku/sonnet/opus)에 따라 `/v1/messages` 요청을 라우팅하며, 지능형 폴백 지원과 토큰 사용량 추적 기능을 제공합니다.

## ✨ 주요 기능

- **멀티 프로바이더 지원**: 설정에 따라 Anthropic, GLM(Z.ai), Kimi로 요청 라우팅
- **티어 기반 라우팅**: 모델을 haiku/sonnet/opus 티어로 자동 분류
- **가중치 선택**: 설정 가능한 가중치로 프로바이더 간 트래픽 분배
- **작업 유형**: 계획(planning), 실행(execution), 리서치(research) 등 다양한 워크플로우에 맞는 라우팅 전략
- **동시성 제한**: 프로바이더별 동시 요청 제한으로 과부하 방지
- **핫 리로드**: 서버 재시작 없이 설정 변경 가능
- **토큰 추적**: 프로바이더/티어별 사용량 및 비용 모니터링
- **토큰 사용량 대시보드**: 실시간 차트가 포함된 내장 웹 대시보드 (React + shadcn/ui)
- **폴백 지원**: 실패 시 자동 재시도
- **CLI 도구**: 작업 전환 및 통계 확인을 위한 `cr` 명령어

## 📦 설치

### 요구사항

- Go 1.25.0 이상
- 사용할 프로바이더의 API 키

### 소스에서 빌드

```bash
git clone https://github.com/roach/claude-router
cd claude-router
make build
```

이 명령으로 두 개의 바이너리가 생성됩니다:
- `bin/claude-router` - 프록시 서버
- `bin/cr` - 라우터 제어용 CLI 도구

### 설정

예제 설정을 복사하고 편집하세요:

```bash
cp config.example.yaml config.yaml
```

환경 변수로 API 키를 설정하세요:

```bash
export ANTHROPIC_API_KEY="your-anthropic-key"
export GT_GLM_AUTH_TOKEN="your-glm-token"
export GT_KIMI_AUTH_TOKEN="your-kimi-token"
```

## 🚀 사용법

### 방법 1: CLI 사용 (권장)

`cr` 명령은 라우터 생명주기를 자동으로 관리합니다:

```bash
# 라우터 시작 및 Claude Code 실행
cr

# 상태 확인
cr status

# 작업 유형 전환
cr set planning         # 고품질 설계
cr set execution-medium # 중간 난이도 실행
cr set research         # 리서치 모드

# 재시작 없이 설정 리로드
cr reload

# 토큰 사용량 통계 보기
cr stats
cr stats reset          # 통계 초기화
```

### 방법 2: 수동 제어

```bash
# 터미널 1: 라우터 시작
make run

# 터미널 2: 라우터를 통해 Claude Code 실행
ANTHROPIC_BASE_URL=http://127.0.0.1:8080 claude
```

### 작업 유형 전환

Control API 또는 CLI로 작업 유형을 전환합니다:

```bash
# CLI 사용
cr set planning

# API 직접 사용
curl -X PUT http://localhost:8080/api/task-type \
  -H "Content-Type: application/json" \
  -d '{"task_type": "execution-hard"}'
```

## ⚙️ 설정

설정 파일은 YAML 형식을 사용하며 다음 구조를 가집니다:

```yaml
server:
  port: 8080
  host: "127.0.0.1"

current_task: default

providers:
  claude:
    base_url: ""
    auth_token_env: "ANTHROPIC_API_KEY"
    timeout_ms: 180000
    max_concurrent: 10
  glm:
    base_url: "https://api.z.ai/api/anthropic"
    auth_token_env: "GT_GLM_AUTH_TOKEN"
    timeout_ms: 300000
    max_concurrent: 20
  glm-premium:          # GLM-5용 별도 설정
    base_url: "https://api.z.ai/api/anthropic"
    auth_token_env: "GT_GLM_AUTH_TOKEN"
    timeout_ms: 300000
    max_concurrent: 3   # 제한적
  kimi:
    base_url: "https://api.kimi.com/coding/"
    auth_token_env: "GT_KIMI_AUTH_TOKEN"
    timeout_ms: 120000
    max_concurrent: 10

# 티어 감지용 모델명 패턴
tier_patterns:
  haiku: ["haiku", "glm-4.7-flash"]
  sonnet: ["sonnet", "glm-5", "kimi-k2.5"]
  opus: ["opus"]

# 작업 유형별 라우팅 규칙
task_types:
  planning:
    opus:
      - provider: claude
        weight: 100
  
  execution-medium:
    sonnet:
      - provider: kimi
        weight: 50
        model: "kimi-k2.5"
      - provider: glm
        weight: 50
        model: "glm-5"

fallback:
  enabled: true
  max_retries: 2

logging:
  level: "info"
  file: "logs/router.log"
  token_stats_db: "logs/stats.db"
```

### 작업 유형 설명

설정에는 다양한 워크플로우에 최적화된 작업 유형이 포함되어 있습니다:

| 작업 유형 | 용도 | 라우팅 전략 |
|-----------|------|-------------|
| `planning` | 고품질 설계/설계 | Opus 단독 (최고 품질) |
| `execution-hard` | 복잡한 구현 | Opus 단독 |
| `execution-medium` | 중간 난이도 | Kimi + GLM 병렬 |
| `execution-easy` | 간단한 작업 | Kimi 단독 (빠르고 저렴) |
| `research` | 정보 수집 | 혼합 분배 |
| `coding` | 일반 코딩 | Claude + GLM 혼합 |
| `default` | 폴백 | Claude 우선 |

### 작업 유형별 워크플로우 예시

사용자의 작업 패턴에 맞춘 권장 설정:

```bash
# 1. 계획 단계 - 고품질 설계
cr set planning
claude  # "이 기능의 아키텍처를 설계해줘" → Opus로 라우팅

# 2. 실행 단계 - 난이도별 분배

# 어려운 구현: Opus 사용
cr set execution-hard
claude  # "이 복잡한 알고리즘을 구현해줘"

# 중간 난이도: Kimi + GLM 병렬
cr set execution-medium
claude  # "이 파일들을 구현해줘" → 병렬 처리로 속도 향상

# 쉬운 작업: Kimi (빠르고 저렴)
cr set execution-easy
claude  # "이 간단한 유틸리티 함수를 작성해줘"
```

### 모델 티어별 프로바이더 선택

특정 티어를 요청하면 라우터가 지능적으로 프로바이더를 선택합니다:

- **haiku** → GLM-4.7-flash (빠르고 저렴)
- **sonnet** → Kimi K2.5 또는 GLM-5 (균형)
- **opus** → Claude Opus (최고 품질)

Claude Code에서 티어 지정:
```
# Opus급 필요
opus 또는 claude-3-opus 입력

# Sonnet급  
sonnet 또는 claude-3-sonnet 입력

# 가벼운 작업
haiku 입력 (자동으로 GLM flash)
```

## 🔧 고급 기능

### 핫 설정 리로드

라우터는 `config.yaml` 변경을 감시하고 자동으로 리로드합니다:

```bash
# config.yaml 편집 후:
cr reload           # CLI로 리로드
# 또는 기다리기 - 자동 리로드 활성화됨
```

### 동시성 제한

각 프로바이더는 자체 동시성 제한을 가집니다:

```yaml
providers:
  glm:
    max_concurrent: 20    # GLM-4.7-flash: 넉넉하게
  glm-premium:
    max_concurrent: 3     # GLM-5: 제한적 (비쌈)
  kimi:
    max_concurrent: 10
  claude:
    max_concurrent: 10    # Opus는 여유있게
```

### 토큰 사용량 추적

사용량 통계 보기:

```bash
cr stats
```

출력 형식:
```json
{
  "claude": {
    "opus": { "input": 15000, "output": 5000, "requests": 10 },
    "sonnet": { "input": 8000, "output": 3000, "requests": 15 }
  },
  "kimi": {
    "sonnet": { "input": 12000, "output": 4000, "requests": 20 }
  }
}
```

### Control API 엔드포인트

| 엔드포인트 | 메서드 | 설명 |
|----------|--------|------|
| `/api/health` | GET | 헬스 체크 |
| `/api/status` | GET | 현재 작업 유형 및 프로바이더 상태 |
| `/api/task-type` | PUT | 작업 유형 변경 |
| `/api/stats` | GET | 토큰 사용량 통계 |
| `/api/stats/reset` | POST | 통계 초기화 |
| `/api/reload` | POST | 설정 강제 리로드 |

## 📊 토큰 사용량 대시보드

라우터에는 토큰 사용량을 실시간으로 시각화하는 내장 웹 대시보드가 포함되어 있습니다. 대시보드는 Go 바이너리에 임베드되어 별도의 프론트엔드 서버가 필요 없습니다.

### 대시보드 접속

라우터가 실행 중이면 브라우저에서 열기:

```
http://127.0.0.1:8080/dashboard
```

### 구성 요소

| 컴포넌트 | 설명 |
|-----------|------|
| **요약 카드** | 총 입력/출력 토큰, 요청 수, 활성 프로바이더 수 |
| **시간별 사용량** | 토큰 소비 라인 차트 (1시간 / 24시간 / 7일) |
| **프로바이더 분포** | 프로바이더별 트래픽 분배 파이 차트 |
| **티어 분포** | haiku / sonnet / opus 사용량 파이 차트 |
| **모델별 사용량** | 요청 모델별 토큰 사용량 바 차트 |
| **요청 테이블** | 최근 요청 목록 (프로바이더, 모델, 티어, 토큰 수) |

대시보드는 30초마다 자동 갱신되며, 연결 상태 표시기가 포함되어 있습니다.

### 대시보드 API 엔드포인트

대시보드를 구동하는 API로, 독립적으로도 사용할 수 있습니다:

| 엔드포인트 | 메서드 | 설명 |
|----------|--------|------|
| `/api/dashboard/summary` | GET | 프로바이더, 모델, 티어별 집계 통계 |
| `/api/dashboard/timeseries?range=1h` | GET | 시간 단위 토큰 사용량 (`1h`, `24h`, `7d`) |
| `/api/dashboard/requests?limit=50` | GET | 최근 요청 기록 |

### 프론트엔드 개발

핫 리로드를 사용한 프론트엔드 개발:

```bash
# 터미널 1: Go 라우터 시작
make run

# 터미널 2: Vite 개발 서버 시작 (API를 :8080으로 프록시)
cd web && bun run dev
```

Vite 개발 서버는 `http://localhost:5173`에서 실행되며, `/api` 요청을 Go 서버로 프록시합니다.

### 빌드

프론트엔드는 React, TypeScript, Tailwind CSS, shadcn/ui, Recharts로 구축되었습니다. `make build` 실행 시 프론트엔드가 컴파일되어 Go 바이너리에 임베드됩니다:

```bash
make build    # web/dist 빌드 → bin/claude-router에 임베드
```

### 기술 스택

| 레이어 | 기술 |
|--------|------|
| UI 프레임워크 | React 19 + TypeScript |
| 스타일링 | Tailwind CSS + shadcn/ui |
| 차트 | Recharts |
| 데이터 저장소 | SQLite (WAL 모드, 비동기 쓰기) |
| 임베딩 | Go `embed` 패키지 |

## 🏗️ 아키텍처

```
┌─────────────┐      ┌──────────────┐      ┌─────────────────┐
│ Claude Code │──────▶ Claude Router│──────▶ Anthropic (Opus)│
└─────────────┘      └──────────────┘      └─────────────────┘
                            │
                            ├──────────────────▶ GLM (Flash/5)
                            │
                            └──────────────────▶ Kimi (K2.5)
```

### 핵심 컴포넌트

| 컴포넌트 | 목적 |
|-----------|---------|
| `internal/proxy` | 라우팅 로직이 포함된 HTTP 프록시 핸들러 |
| `internal/router` | 티어 감지, 가중치 선택, 제한 관리 |
| `internal/config` | 핫 리로드 지원 YAML 설정 로딩 |
| `internal/control` | Control API + 대시보드 API 엔드포인트 |
| `internal/storage` | SQLite 기반 토큰 사용량 저장소 |
| `internal/logging` | 토큰 사용량 추적 |
| `web/` | React + shadcn/ui 대시보드 프론트엔드 |
| `cmd/cr` | 작업 전환용 CLI 도구 |

## 🧪 테스트

```bash
# 단위 테스트 실행
make test

# 엔드투엔드 테스트 실행
./scripts/e2e-test.sh
```

## 🤝 기여

1. 저장소 포크
2. 기능 브랜치 생성 (`git checkout -b feature/amazing-feature`)
3. 변경사항 커밋 (`git commit -m 'Add amazing feature'`)
4. 브랜치 푸시 (`git push origin feature/amazing-feature`)
5. Pull Request 열기

## 📝 라이선스

MIT 라이선스

## 🙏 감사의 말

- 여러 프로바이더 간 LLM 요청을 지능적으로 라우팅할 필요에서 영감을 받음
- Claude Code 생태계를 위해 제작됨
- 뛰어난 표준 라이브러리 도구를 제공한 Go 커뮤니티에 감사

---

**참고**: 이것은 Anthropic의 공식 제품이 아닙니다. 사용은 자신의 책임하에 해주세요.
