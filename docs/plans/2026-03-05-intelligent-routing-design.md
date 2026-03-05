# Intelligent Routing Design: Dynamic Feedback-Driven Weights

> Date: 2026-03-05
> Status: Draft

## Problem
The current routing strategy uses static weights defined in `config.yaml`. This approach lacks:
1. **Context Awareness**: High-intelligence models (Claude) should be prioritized for difficult tasks (planning/complex coding), while faster, stable models (Kimi) can handle simpler tasks.
2. **Real-time Adaptability**: Network instability (e.g., z.ai's intermittent failures) is not factored into weights dynamically.
3. **User Feedback Integration**: There is no mechanism to refine provider weights based on actual output quality perceived by the user.

## Solution
Implement a **Multi-Criteria Decision Making (MCDM)** routing system that calculates dynamic utility scores for each provider based on task difficulty, real-time stability metrics, and historical user feedback.

## Mathematical Model

### 1. Provider Variables (State)
For each provider $j$, we maintain the following metrics:
- $I_j \in [0, 1]$: **Intelligence Score**. Represents the model's reasoning capability.
- $S_j \in [0, 1]$: **Stability Score**. Represents the network reliability and API uptime.
- $SR_j \in [0, 1]$: **Success Rate**. Moving average of successful vs. failed requests.
- $L_j$: **Latency Score**. Normalized inverse of response time.
- $C_{max,j}$: **Concurrency Limit**. Maximum allowed parallel requests.
- $C_{active,j}$: **Active Requests**. Current number of ongoing requests.

### 2. Request Variables (Context)
For each incoming request $i$:
- $D_i \in [0, 1]$: **Task Difficulty**. (e.g., `planning`=0.9, `research`=0.7, `quick_fix`=0.3).

### 3. Utility Function ($U_{ij}$)
The probability of selecting provider $j$ for request $i$ is proportional to its utility score:

$$U_{ij} = w_1 \cdot (I_j \cdot D_i) + w_2 \cdot (SR_j \cdot S_j) - \text{Penalty}(C_{active,j} \ge C_{max,j})$$

Where:
- $w_1, w_2$: Global weights for Intelligence vs. Stability.
- **Intelligence Term**: $(I_j \cdot D_i)$ ensures that for high $D_i$, high $I_j$ models get significantly higher scores.
- **Stability Term**: $(SR_j \cdot S_j)$ penalizes providers with poor recent performance or low intrinsic stability.
- **Concurrency Penalty**: A hard penalty or exclusion if $C_{active,j}$ reaches $C_{max,j}$.

### 4. Selection (Softmax)
To avoid over-saturation of a single provider and allow for exploration:
$$P(j) = \frac{e^{U_{ij} / \tau}}{\sum_{k} e^{U_{ik} / \tau}}$$
$\tau$ (Temperature) controls the randomness. Low $\tau$ makes it deterministic (pick the best), high $\tau$ spreads requests.

## Feedback Mechanisms

### 1. Automatic Feedback (Network/Passive)
Update $SR_j$ after every request using **Exponential Moving Average (EMA)**:
$$SR_j \leftarrow \alpha \cdot \text{Success} + (1 - \alpha) \cdot SR_j$$
Where $\text{Success} = 1$ for 200 OK, $0$ for errors. $\alpha$ (e.g., 0.1) determines how fast the system forgets old failures.

### 2. Manual Feedback (User/Active)
User provides a rating $R \in [1, 5]$ for a specific response.
Update $I_j$ using a learning rate $\eta$:
$$I_j \leftarrow I_j + \eta \cdot \left(\frac{R-1}{4} - I_j\right)$$
This adjusts the provider's perceived intelligence over time based on actual human satisfaction.

## Implementation Plan

### Phase 1: Storage (SQLite)
Create/Update `provider_metrics` table:
```sql
CREATE TABLE provider_metrics (
    provider_id TEXT PRIMARY KEY,
    intelligence REAL DEFAULT 0.5,
    stability REAL DEFAULT 0.9,
    success_rate REAL DEFAULT 1.0,
    total_requests INTEGER DEFAULT 0,
    total_errors INTEGER DEFAULT 0,
    last_updated DATETIME
);
```

### Phase 2: Router Logic (`internal/router`)
1. **Metric Store**: A thread-safe in-memory cache of `provider_metrics` synced with SQLite.
2. **Dynamic Selector**:
    - Extract `task_type` from request or context.
    - Map `task_type` to $D_i$.
    - Calculate $U_{ij}$ for all eligible providers.
    - Perform Weighted Random Selection.
3. **Observer**: Hook into the `proxy` response to update $SR_j$ and $L_j$ automatically.

### Phase 3: Feedback API (`internal/control`)
Add an endpoint to receive user ratings:
`POST /api/feedback`
Body: `{"request_id": "...", "rating": 5}`

## Specific Provider Initial Weights (Calibration)

| Provider | $I_j$ (Base) | $S_j$ (Base) | $C_{max}$ | Note |
|----------|--------------|--------------|-----------|------|
| Claude   | 0.95         | 0.95         | 0         | High accuracy, very stable |
| Kimi     | 0.85         | 0.98         | 10        | Fast, stable, Sonnet-level |
| z.ai     | 0.80         | 0.60         | 2         | Unstable network, low concurrency |

## Verification & Testing
1. **Mathematical Validation**: Script to simulate 10,000 requests with varying $D_i$ and error injections to verify distribution.
2. **Convergence Test**: Verify that if a provider starts failing (SR drops), its selection probability decreases as expected.
3. **Feedback Test**: Manually send low ratings to a high-score provider and verify its $I_j$ decreases.
