# Integration Measurement Contract v1.0

Nov 29, 2026 · @Chief

## Header and Rules of Derivation

Every parameter the Integration Contract requires (Part 0.6) is computed from measured or declared inputs by a formula in this document; no parameter value may be chosen by intuition, copied from another system, or taken from a vendor's "typical" value.

```yaml
---
agent_role: "Measurement Authority for integration parameters"
trigger: "ON_PARAMETER_DECLARATION | ON_PARAMETER_REVIEW | ON_MEASUREMENT_CHANGE"
scope: "Every parameter referenced by Integration Contract 1.0 Part 0.6 and Structure Contract 3.0"
mode: "Zero-compromise. A value without formula ID, inputs and sources fails CI"
contract_version: "1.0.0"
companions: ["Package & Feature Structure Contract 3.0.0", "Integration Contract 1.0.0"]
---
```

### The six rules of derivation (M-R1 to M-R6, MUST)

```text
M-R1  Every parameter value = f(inputs), where f is a formula ID from this document.
M-R2  Every input is exactly one of:
      ├── MEASURED   from production or load-test data, with window, sample size and query
      ├── DOCUMENTED from a vendor page, contract or regulation, with link
      └── DECLARED   a policy choice (a target, a risk tolerance), with ADR link, owner, date
M-R3  A formula's validity conditions (listed under each formula) are checked and recorded.
      A condition that does not hold ──► the formula is not used ──► measure directly instead.
M-R4  Rounding always moves toward safety:
      timeouts, limits, concurrency caps ──► round DOWN when exceeding them causes harm
      retention, lead times, overlaps    ──► round UP
M-R5  Units are explicit and checked (Part 0.2). A dimensionally inconsistent formula is a defect.
M-R6  A derived value is recomputed when any input changes beyond its declared tolerance (Part XIV).
```

### What "no assumption" means here

No formula is assumption-free: queueing models assume arrival patterns, independence formulas assume independence. This contract never hides that. Each formula lists its validity conditions, and M-R3 forces you to either verify them on your data or replace the model with direct measurement. Policy targets (an SLO, an acceptable risk) are not assumptions either; they are DECLARED inputs with an owner, a reason and a date.

## Part 0: Notation, Units and Valid Measurement

A formula is only as good as its inputs; this part fixes the notation and defines what makes a measurement admissible as an input.

### 0.1 Notation

| Symbol | Meaning |
| --- | --- |
| λ | Arrival rate (requests or events per second) |
| μ | Service rate of one server, worker, partition or consumer (per second) |
| c | Number of parallel servers, workers or connections |
| ρ | Utilization, λ / (c·μ) |
| L | Latency random variable (seconds), measured at our adapter |
| Q\_q(X) | The q-quantile of X (for example Q\_0.99(L) = p99 latency) |
| E\[X\] | Expected value (mean) of X |
| p | Probability of failure of one attempt |
| a | Maximum attempts (1 = no retry) |
| A | Availability, as a fraction of successful requests |
| S | SLO target, as a fraction (declared) |
| D | Deadline of a route (seconds) |
| W | Time spent in a system (wait + service) |
| n | Sample size |
| α | Accepted probability of a wrong conclusion (declared risk) |
| τ | A time tolerance (clock, signature window) |
| ⌈x⌉, ⌊x⌋ | Round up, round down (M-R4) |

### 0.2 Units (M-R5)

| Quantity | Unit | Never mixed with |
| --- | --- | --- |
| Time, latency, deadlines | seconds (s) | milliseconds in the same formula |
| Rates | per second (s⁻¹) | per minute, per hour |
| Sizes | bytes (B) | bits, KB vs KiB ambiguity |
| Money | integer minor units + currency (Integration Contract I-140) | floats |
| Fractions and probabilities | dimensionless, 0 to 1 | percentages inside formulas |

Convert at the input boundary, once. Percentages appear only in human-facing text.

### 0.3 Admissible measurements (M-V1 to M-V8, MUST)

```text
M-V1  WHERE   latency and errors are measured at OUR adapter (client side), not taken from
              the dependency's own dashboards; both MAY be shown, only ours feeds formulas
M-V2  WINDOW  every measurement records start, end and resolution; windows cover at least
              one full business cycle of the integration (declared: daily, weekly, monthly)
M-V3  PEAK    rates used for capacity are peak quantiles over the window, never averages:
              λ_peak = Q_q(λ measured per interval), q and interval declared
M-V4  SAMPLE  sample size meets Part I.3 for the quantile or proportion being estimated
M-V5  NO TRIM outliers are never removed; a measurement artifact is fixed at the source
              and the window is re-measured
M-V6  OPEN    load tests record latency from the INTENDED send time, not the actual send
      LOOP    time, so a stalled generator cannot hide queueing (coordinated omission)
M-V7  STABLE  the input is stationary over the window: the quantile of the first half and
              the second half differ by less than a declared tolerance; otherwise split the
              window and use the worse half
M-V8  STORED  the query, the raw data location and its retention are recorded (Part XIV)
```

### 0.4 Histogram resolution

Quantiles computed from bucketed histograms are only as precise as the bucket containing them. The reported quantile lies somewhere in its bucket:

```latex
Q_q(L) \in [\,b_{k-1},\; b_k\,] \quad \text{where bucket } k \text{ contains the } q\text{-th fraction of observations}
```

Rule: for every quantile that feeds a formula, use the upper bound b\_k when the derived parameter must cover the latency (timeouts, budgets), and the lower bound b\_(k−1) when it must stay below it (alert thresholds on speed). Bucket boundaries are chosen so that relative width (b\_k − b\_(k−1)) / b\_k is below the declared precision for the quantiles in use.

## Part I: Statistics Toolkit

Eight formulas turn raw measurements into defensible inputs: quantiles with confidence bounds, proportions with confidence bounds, and the sample sizes each needs.

### I.1 Quantiles

**M-01 Empirical quantile.** For n sorted observations x₍₁₎ ≤ … ≤ x₍ₙ₎:

```latex
\hat{Q}_q = x_{(\lceil n q \rceil)}
```

**M-02 Distribution-free upper confidence bound on a quantile.** The true Q\_q lies below x₍ᵣ₎ with confidence at least 1 − α, where r is the smallest rank satisfying the binomial condition. No distributional assumption is needed.

```latex
r_U = \min\Big\{ r : \Pr\big[\mathrm{Bin}(n, q) \le r - 1\big] \ge 1 - \alpha \Big\}, \qquad Q_q \le x_{(r_U)} \text{ with confidence } 1-\alpha
```

Normal approximation, usable only when n·q·(1 − q) is large enough that the binomial is close to normal (check against the exact rank; M-R3):

```latex
r_U \approx \Big\lceil n q + z_{1-\alpha}\sqrt{n q (1-q)} \Big\rceil
```

If r\_U > n, the sample cannot bound that quantile: collect more data (M-03).

**M-03 Minimum sample for a tail quantile.** To have at least k observations beyond the q-quantile (k declared, the number of tail points you require to trust it):

```latex
n \ge \frac{k}{1 - q}
```

### I.2 Proportions (error rates, mismatch rates)

**M-04 Exact upper confidence bound (Clopper–Pearson).** With m failures in n trials, B⁻¹ the inverse regularized incomplete beta function:

```latex
p_U = B^{-1}\big(1-\alpha;\; m+1,\; n-m\big)
```

Special case m = 0:

```latex
p_U = 1 - \alpha^{1/n} \;\approx\; \frac{-\ln \alpha}{n}
```

**M-05 Sample size to demonstrate a rate below a limit, with zero failures observed.** p\_max and α declared:

```latex
n \ge \frac{\ln \alpha}{\ln(1 - p_{max})}
```

If one or more failures occur, M-05 no longer applies; evaluate M-04 with the observed m.

**M-06 Wilson interval** (for dashboards and monitoring, where a two-sided interval is wanted). With p̂ = m/n and z = z\_(1−α/2):

```latex
\frac{\hat{p} + \frac{z^2}{2n} \pm z\sqrt{\frac{\hat{p}(1-\hat{p})}{n} + \frac{z^2}{4n^2}}}{1 + \frac{z^2}{n}}
```

**M-07 Difference of two proportions** (canary versus baseline). Upper bound on how much worse the canary's rate p₁ is than the baseline's p₂:

```latex
\Delta_U = (\hat{p}_1 - \hat{p}_2) + z_{1-\alpha}\sqrt{\frac{\hat{p}_1(1-\hat{p}_1)}{n_1} + \frac{\hat{p}_2(1-\hat{p}_2)}{n_2}}
```

Validity (M-R3): each of n₁p̂₁, n₁(1 − p̂₁), n₂p̂₂, n₂(1 − p̂₂) must be large enough for the normal approximation. When any count is small (rare errors are the usual case), use an exact test (Fisher's exact test or an exact binomial bound on each arm) instead.

### I.3 Stationarity

**M-08 Window stability check** (implements M-V7). Split the window into halves h₁, h₂; ε declared:

```latex
\frac{\big|\,\hat{Q}_q(h_1) - \hat{Q}_q(h_2)\,\big|}{\hat{Q}_q(h_1 \cup h_2)} \le \varepsilon
```

Fail ──► the input is not stationary ──► use max(Q̂\_q(h₁), Q̂\_q(h₂)) for parameters that must cover the value, and record the instability.

## Part II: Availability Composition

Availability of a route is bounded by its dependencies; this part gives bounds that hold without any independence assumption, and the tighter formulas that may be used only after independence is measured.

### II.1 Measuring availability

**M-10 Request-based availability** over a window, with good = requests that met their SLO definition (success and within latency target):

```latex
\hat{A} = \frac{N_{good}}{N_{total}}, \qquad A_L = 1 - p_U \text{ with } p_U \text{ from M-04 using } m = N_{total} - N_{good}
```

Planning formulas use the lower bound A\_L, never Â (M-R4).

### II.2 Serial dependencies (all must succeed)

**M-11 Assumption-free bounds** (union bound and minimum; hold for any correlation between failures):

```latex
\max\Big(0,\; 1 - \sum_{i=1}^{n} (1 - A_i)\Big) \;\le\; A_{serial} \;\le\; \min_i A_i
```

**M-12 Independent failures** (use only when M-17 confirms independence):

```latex
A_{serial} = \prod_{i=1}^{n} A_i
```

### II.3 Redundant dependencies (any one suffices)

**M-13 Assumption-free lower bound**, and the independent form:

```latex
A_{redundant} \ge \max_i A_i \qquad\qquad A_{redundant}^{indep} = 1 - \prod_{i=1}^{n} (1 - A_i)
```

Redundancy that shares a failure cause (same region, same vendor, same credentials, same DNS) gains nothing beyond max A\_i until independence is measured.

### II.4 Fallbacks and degraded modes

**M-14 Primary with fallback.** c = fraction of primary failures for which the fallback applies (measured), A\_(f|p̄) = availability of the fallback **measured during primary failures** (conditional, because failures correlate):

```latex
A_{eff} = A_p + (1 - A_p)\, c\, A_{f \mid \bar{p}}
```

**M-15 User-visible availability with a degradation mode.** d = fraction of requests during dependency failure that the degraded mode serves acceptably (measured in game days, Integration Contract I-114):

```latex
A_{user} = A + (1 - A)\, d
```

### II.5 Feasibility and budget allocation

**M-16 Feasibility of a route SLO S.** A route with own availability A₀ and serial dependencies A₁…Aₙ can only promise S if the assumption-free lower bound reaches it:

```latex
1 - \sum_{i=0}^{n} (1 - A_{L,i}) \;\ge\; S
```

Fail ──► the SLO is infeasible as designed ──► remove synchronous dependencies (TELL instead of ASK), add a measured fallback (M-14), or declare a lower S.

**M-16a Unavailability budget allocation.** Split the route's budget 1 − S into per-dependency allowances u\_i (declared), which then become each dependency's required availability:

```latex
\sum_{i=0}^{n} u_i \le 1 - S, \qquad A_{required,i} = 1 - u_i
```

### II.6 Checking independence

**M-17 Joint failure test.** Over aligned time intervals, compare the measured probability that both dependencies fail with the product of their individual failure probabilities:

```latex
\hat{P}(F_i \cap F_j) \;\le\; \hat{P}(F_i)\,\hat{P}(F_j)\,(1 + \varepsilon)
```

ε declared. If the joint rate exceeds the product beyond ε, failures are correlated: M-12 and the independent form of M-13 are forbidden for that pair.

### II.7 Synchronous chain depth

**M-18 Ceiling of an ASK chain.** Each synchronous hop multiplies exposure. For a chain of k hops whose lower-bound availabilities are A\_L,1…A\_L,k, the assumption-free floor is:

```latex
A_{chain} \ge 1 - \sum_{j=1}^{k} (1 - A_{L,j})
```

This is the quantitative reason for the Structure Contract's ASK depth limit (X-06) and for Integration Contract I-17: each removed hop removes one term from the sum.

## Part III: SLOs, Error Budgets and Burn-Rate Alerts

An SLO is a DECLARED target; everything derived from it (error budget, alert thresholds, detection time, time to exhaustion) is computed, never chosen.

### III.1 Error budget

**M-20 Budget in requests** over the SLO period P with N\_P requests (forecast from measured traffic, M-V3):

```latex
B = (1 - S)\, N_P
```

**M-21 Budget consumed so far** with N\_bad bad requests since the period began:

```latex
f_{used} = \frac{N_{bad}}{B}
```

**M-22 Minimum traffic for a request-based SLO.** If the budget is smaller than k\_min requests (declared: the smallest count of bad requests that should be allowed before the SLO is breached), one incident spends the whole budget and the SLO is meaningless:

```latex
(1 - S)\, N_P \ge k_{min}
```

Fail ──► the route is low-traffic ──► add synthetic probes to raise N\_P, lengthen P, or evaluate with M-04 confidence bounds instead of a raw ratio.

### III.2 Burn rate

**M-23 Burn rate** over a window w, with ê\_w the measured bad-request fraction in that window:

```latex
b_w = \frac{\hat{e}_w}{1 - S}
```

b = 1 spends exactly the budget over the period; b > 1 spends it early.

**M-24 Fraction of the period budget consumed** by burning at rate b for duration t:

```latex
f = \frac{b\, t}{P}
```

**M-25 Time to exhaustion** at the current burn rate:

```latex
T_{exh} = \frac{(1 - f_{used})\, P}{b}
```

### III.3 Alert thresholds

**M-26 Burn-rate threshold for an alert.** Declare the budget fraction f\_alert that may be consumed within window w before someone must act. The alert fires when the burn rate over w exceeds:

```latex
b_{alert} = \frac{f_{alert}\, P}{w}
```

**M-27 Multi-window rule.** Each alert evaluates a long window w\_L and a short window w\_S = w\_L / k (k declared); both must exceed b\_alert. The long window prevents noise; the short window makes the alert stop quickly after recovery.

```latex
\text{fire} \iff b_{w_L} \ge b_{alert} \;\wedge\; b_{w_S} \ge b_{alert}
```

Each SLO declares at least two alert tiers (a fast, paging tier and a slow, ticket tier), each with its own (f\_alert, w\_L, k).

**M-28 Detection time.** For a sudden, sustained bad fraction e starting from zero, a sliding window of length w reaches the threshold error fraction e\_th = b\_alert (1 − S) after:

```latex
t_{detect} = w\, \frac{e_{th}}{e} \quad (e \ge e_{th}), \qquad \text{budget spent before detection} = \frac{e\, t_{detect}}{(1-S)\, P}
```

Verify for e = 1 (full outage) that t\_detect meets the declared maximum detection time; otherwise shorten w or raise f\_alert.

### III.4 Latency SLOs

**M-29 Latency SLO as a proportion.** Declare target latency T and target fraction S\_L. A request is good when L ≤ T:

```latex
\hat{A}_{lat} = \frac{\#\{L_i \le T\}}{n} \ge S_L
```

This feeds M-20 to M-28 unchanged. Latency SLOs are never stated as averages.

### III.5 Dependency SLOs against vendor SLAs

**M-30 Gap check.** For each dependency, compare the required availability from M-16a with the vendor's contracted SLA A\_SLA (DOCUMENTED) and the measured A\_L:

```latex
\text{gap}_i = A_{required,i} - \min(A_{SLA,i},\, A_{L,i})
```

gap\_i > 0 ──► the dependency cannot carry its share ──► the integration's degradation mode or fallback must cover the gap (M-14, M-15), proven by measurement.

## Part IV: Deadlines, Timeouts and Hedging

Every timeout is derived from a measured latency quantile and the route's declared deadline, and every layer's timeout is strictly shorter than the layer that calls it.

### IV.1 Route deadline budget

**M-40 Budget inequality.** For hops executed one after another, and for parallel branches (critical path):

```latex
\sum_{j \in \text{sequence}} b_j \le D \qquad\qquad b_{parallel} = \max_{k \in \text{branches}} b_k
```

**M-41 Choosing per-hop budgets without a distributional assumption.** Give hop j the budget b\_j = Q\_(q\_j)(L\_j), the measured q\_j-quantile of its latency (upper histogram bound, Part 0.4). By the union bound, the probability that any hop exceeds its budget is at most the sum of the tail fractions, whatever the correlation between hops:

```latex
\Pr\Big[\exists j : L_j > Q_{q_j}(L_j)\Big] \le \sum_j (1 - q_j)
```

So the route's latency SLO S\_L is met by budgets when:

```latex
\sum_j (1 - q_j) \le 1 - S_L \quad\text{and}\quad \sum_j Q_{q_j}(L_j) \le D
```

If no choice of q\_j satisfies both, the route is infeasible as designed: remove a hop, make it asynchronous, or declare a longer D.

### IV.2 Per-attempt timeout

**M-42 Timeout from the latency distribution.** A timeout t cuts every call slower than t, so its truncation rate is the measured fraction above t. Declare the error share u\_t the timeout may cause (part of the error budget, M-16a):

```latex
t_{attempt} = \min\Big( Q_{1-u_t}(L),\; D_{rem} \Big), \qquad \text{truncation rate} = 1 - F_L(t_{attempt}) \le u_t
```

F\_L is the measured cumulative distribution of latency. Validity (M-R3): measured on successful and failed calls alike, under representative load.

**M-43 Start-attempt gate.** An attempt starts only if the remaining deadline covers the dependency's latency at a declared quantile q\_s; otherwise it fails fast:

```latex
D_{rem} \ge Q_{q_s}(L)
```

### IV.3 Propagation and nesting

**M-44 Deadline passed to a callee.** Subtract our own remaining work and the measured return-path time:

```latex
D_{callee} = D_{rem} - Q_{q}(t_{self}) - Q_{q}(t_{return})
```

**M-45 Strictly nested timeouts.** For layers from outer (1) to inner (m), with o\_k the measured overhead between layers k and k+1:

```latex
t_k > t_{k+1} + Q_q(o_k) \quad \text{for all } k
```

Violation ──► the outer layer gives up while inner work continues: orphaned work, duplicate effects on retry.

**M-46 Database timeouts inside a service hop** (Structure Contract VII.2):

```latex
\text{lock\_timeout} < \text{statement\_timeout} < b_{service} - Q_q(t_{non\text{-}db})
```

### IV.4 Hedging (idempotent reads only)

**M-47 Hedge delay and its cost.** Send a second request after delay h = Q\_(q\_h)(L). The expected extra load is the fraction of requests still running at h:

```latex
\text{extra load} = \Pr[L > h] = 1 - q_h \le r_{hedge}
```

r\_hedge is the declared hedging budget, counted inside the retry budget (M-58). The latency benefit is measured, not computed: hedged and unhedged latency quantiles are compared on live traffic before hedging is enabled, because the formula min(L₁, h + L₂) only describes the benefit when the two attempts' latencies are independent, which a shared backend rarely guarantees.

## Part V: Retries, Backoff and Amplification

The number of attempts, the backoff schedule and the retry budget are all derived from three measurements: per-attempt latency, the duration of transient failures, and the dependency's capacity.

### V.1 Amplification

**M-50 Worst-case amplification across layers.** If layers 1…m each make up to a\_k attempts, one user request can produce up to:

```latex
N_{max} = \prod_{k=1}^{m} a_k
```

This is why retries are allowed in exactly one layer (Structure Contract R-01, Integration Contract I-14): with that rule N\_max = a.

**M-51 Expected attempts in one layer.** With per-attempt failure probability p, independent across attempts:

```latex
E[N] = \sum_{k=0}^{a-1} p^k = \frac{1 - p^a}{1 - p}
```

Assumption-free bounds: 1 ≤ N ≤ a. During an outage p → 1 and E\[N\] → a: the dependency receives a times its normal load exactly when it is least able to handle it.

**M-52 Load offered to the dependency:**

```latex
\lambda_{dep} = \lambda\, E[N] \;\le\; \lambda\, a
```

### V.2 Are retries worth it?

**M-53 Retry recovery rate** (measured, no independence assumption). Of the calls that failed their first attempt and were retried, the fraction that eventually succeeded:

```latex
r_s = \frac{\#\{\text{retried calls that succeeded}\}}{\#\{\text{retried calls}\}}
```

If the upper confidence bound of r\_s (M-04 applied to successes) is below the declared minimum r\_s,min, retries are not recovering anything: set a = 1 and rely on the degradation mode or queue-for-later.

### V.3 Schedule

**M-54 Full-jitter exponential backoff.** Before attempt k+1 (k ≥ 1), wait a uniformly random time up to the capped exponential (base β₀ and cap β\_max declared, derived in M-56):

```latex
\delta_k \sim \mathcal{U}\big(0,\; \min(\beta_{max},\; \beta_0\, 2^{k-1})\big), \qquad E[\delta_k] = \tfrac{1}{2}\min(\beta_{max},\; \beta_0\, 2^{k-1})
```

**M-55 Maximum attempts from the time budget.** The worst case (every attempt times out, every wait is maximal) must fit the vendor-hop budget b\_vendor from M-41:

```latex
a^{*} = \max\Big\{ a : a\, t_{attempt} + \sum_{k=1}^{a-1} \min(\beta_{max},\, \beta_0\, 2^{k-1}) \le b_{vendor} \Big\}
```

**M-56 Backoff base from measured transient-failure duration.** Let T\_r be the measured duration of transient failure episodes (from first failure to first success). Retries help only if the total waiting time covers the declared quantile q\_r of T\_r within a\*:

```latex
\sum_{k=1}^{a^{*}-1} \min(\beta_{max},\, \beta_0\, 2^{k-1}) \ge Q_{q_r}(T_r)
```

If no β₀ satisfies both M-55 and M-56, the transient failures outlast the request: synchronous retry cannot help, so the operation is queued (Integration Contract IX.1 queue mode) instead.

**M-57 Server-directed delay.** When the dependency returns Retry-After R:

```latex
t_{next} = t_{now} + \max(\delta_k,\, R), \qquad R > D_{rem} \;\Rightarrow\; \text{stop and queue, never wait past the deadline}
```

### V.4 Retry budget

**M-58 Budget ratio from dependency capacity.** Retries may not exceed a fraction r of first attempts over a rolling window. The offered load is then bounded regardless of failure rate:

```latex
\lambda_{dep} \le (1 + r)\, \lambda
```

Choose r from the capacity or quota share C\_dep available to this caller (DOCUMENTED or MEASURED) and the measured peak λ\_peak:

```latex
r \le \frac{C_{dep}}{\lambda_{peak}} - 1 \qquad (\text{if the right side} < 0 \text{, the caller exceeds its share even without retries: fix capacity first})
```

Hedging (M-47) consumes the same budget: r\_hedge + r\_retry ≤ r.

## Part VI: Circuit Breakers, Bulkheads and Pools

Breaker thresholds are set so a healthy dependency almost never trips them and a failing one is detected within a declared time; concurrency limits are derived from arrival rate and latency, and capped by what the dependency and the process can hold.

### VI.1 Circuit breaker

Inputs: p₀ = measured failure rate of the healthy dependency (upper bound from M-04), λ\_min = lowest measured traffic rate in which the breaker must still work, t\_det = declared maximum detection time, α\_trip = declared acceptable false-trip probability per window.

**M-60 Minimum request volume** before the breaker may decide. The window must contain enough calls:

```latex
N_{min} \le \lambda_{min}\, t_{det}
```

If N\_min computed by M-61 exceeds λ\_min · t\_det, the breaker cannot meet t\_det at low traffic: lengthen t\_det for that traffic band or detect with synthetic probes.

**M-61 Trip threshold θ** (fraction of failed calls in the window). Choose the smallest θ for which a healthy dependency trips with probability at most α\_trip:

```latex
\theta = \min\Big\{ \theta' : \Pr\big[\mathrm{Bin}(N_{min}, p_0) \ge \lceil \theta' N_{min} \rceil\big] \le \alpha_{trip} \Big\}
```

Normal approximation (only when N\_min·p₀ is large enough; otherwise use the exact form above):

```latex
\theta \approx p_0 + z_{1-\alpha_{trip}} \sqrt{\frac{p_0 (1 - p_0)}{N_{min}}}
```

Throttling responses are excluded from the failure count (Integration Contract IV.5).

**M-62 Open duration.** Probing before the dependency can recover only adds load. Use the measured transient-failure duration T\_r (same input as M-56):

```latex
t_{open} \ge Q_{q_r}(T_r)
```

**M-63 Half-open probe count.** Close the breaker only if n\_probe consecutive probes succeed. A dependency still failing at rate θ passes all probes with probability (1 − θ)^n\_probe; require that to be at most α\_close (declared):

```latex
n_{probe} \ge \frac{\ln \alpha_{close}}{\ln(1 - \theta)}
```

### VI.2 Bulkhead (concurrency limit per dependency)

**M-64 Little's law** (holds for any stable system, no distributional assumption): mean in-flight calls equal arrival rate times mean time in the system:

```latex
E[C] = \lambda\, E[W]
```

**M-65 Limit from measured concurrency.** Sizing by the mean starves peaks, so the limit uses the measured q\_c-quantile of in-flight calls at peak, bounded by what can possibly be in flight under the timeout:

```latex
C_{limit} = \min\Big( Q_{q_c}(C_{measured}),\; N_{arrivals}(t_{attempt})_{max},\; C_{dep\,share} \Big)
```

N\_arrivals(t)\_max is the measured maximum number of arrivals in any interval of length t\_attempt (no call can be in flight longer than its timeout). C\_dep share is the concurrency the dependency grants this caller (DOCUMENTED or agreed).

**M-66 Process capacity.** All bulkheads together fit what the process can hold (threads, file descriptors, memory per in-flight call m\_k, all measured):

```latex
\sum_k C_{limit,k} \le C_{process}, \qquad \sum_k C_{limit,k}\, m_k \le M_{available}
```

### VI.3 Connection pools

**M-67 Pool size per replica.** With h = measured connection hold time per operation and λ\_db,peak per replica:

```latex
c_{pool} \ge \lambda_{db,peak}\, Q_{q}(h)
```

**M-68 Database-wide cap.** Across n\_r replicas of every service sharing the database, keeping R\_admin connections reserved for administration and migrations (declared):

```latex
\sum_{\text{services}} n_r\, c_{pool} \le \text{max\_connections}_{db} - R_{admin}
```

Autoscaling raises n\_r, so M-68 is evaluated at the autoscaler's maximum replica count, not the current one.

## Part VII: Capacity, Queueing, Rate Limiting and Fairness

Capacity comes from a measured latency-versus-load curve; queueing formulas are used only where their arrival and service assumptions are verified, and rate limits are derived from the vendor's documented limit and the fairness policy.

### VII.1 Utilization and instance count

**M-70 Utilization and stability.** μ = maximum sustainable throughput of one instance, measured by an open-loop load test (M-V6):

```latex
\rho = \frac{\lambda}{c\, \mu} < 1
```

**M-71 Maximum safe utilization from the load curve.** Run the load test at increasing λ and record the latency quantile used in the route budget. ρ\_max is the highest measured utilization at which that quantile still meets its budget (M-41):

```latex
\rho_{max} = \max\Big\{ \rho : Q_{q}\big(L \mid \rho\big) \le b_{hop} \Big\}
```

**M-72 Instances needed.** g = declared growth over the planning horizon (from the measured traffic trend):

```latex
c = \left\lceil \frac{\lambda_{peak}\,(1 + g)}{\mu\, \rho_{max}} \right\rceil
```

**M-73 Headroom** at current peak:

```latex
H = 1 - \frac{\lambda_{peak}}{c\, \mu\, \rho_{max}}
```

### VII.2 Queueing models (only after validation)

**M-74 Erlang C (M/M/c).** Validity (M-R3): inter-arrival times and service times both measured to be close to exponential (coefficient of variation near 1, M-75). With offered load A = λ/μ and A < c:

```latex
P_{wait} = \frac{\frac{A^c}{c!}\,\frac{c}{c - A}}{\sum_{k=0}^{c-1}\frac{A^k}{k!} + \frac{A^c}{c!}\,\frac{c}{c - A}}, \qquad \Pr[W_q > t] = P_{wait}\, e^{-(c\mu - \lambda)\, t}
```

**M-75 Variability check and the general approximation.** Measure the coefficients of variation of inter-arrival times (c\_a) and service times (c\_s). If either differs from 1 beyond a declared tolerance, M-74 is not used. Kingman's approximation for a single server then shows how variability, not just load, drives waiting:

```latex
c_a = \frac{\sigma_{interarrival}}{E[\text{interarrival}]}, \quad c_s = \frac{\sigma_{service}}{E[S]}, \qquad E[W_q] \approx \frac{\rho}{1 - \rho}\cdot\frac{c_a^2 + c_s^2}{2}\cdot E[S]
```

Kingman is a heavy-traffic approximation: it orients design but does not replace the measured load curve (M-71) for setting parameters.

### VII.3 Rate limiting

**M-76 Token bucket guarantee.** A bucket with refill rate r and size b admits, in any interval of length T:

```latex
N(T) \le b + r\, T
```

**M-77 Fitting a vendor limit.** If the vendor allows N\_v requests per window W\_v (DOCUMENTED), the bucket must not exceed it over any window of that length:

```latex
b + r\, W_v \le N_v \quad\Longrightarrow\quad b = N_v - r\, W_v, \qquad 0 < r \le \frac{N_v}{W_v}
```

This is a trade-off, not a default: a higher r leaves less burst. Because M-76 bounds every interval of length W\_v, the limit holds whether the vendor counts by sliding or fixed windows. Network jitter can bunch requests on arrival, so include the measured delay variation j = Q\_q(arrival delay) − min(arrival delay):

```latex
b + r\,(W_v + j) \le N_v
```

**M-78 Splitting a limit across replicas without a shared limiter.** With n\_max = the autoscaler's maximum replicas:

```latex
r_i = \frac{r}{n_{max}}, \qquad b_i = \frac{b}{n_{max}}
```

This wastes capacity when traffic is uneven; a shared limiter removes the waste and is required when measured per-replica traffic imbalance exceeds a declared ratio.

### VII.4 Tenant fairness

**M-79 Max-min fair share with weights.** Rate r shared among active tenants with demands d\_t and declared weights w\_t. Find the level ℓ such that:

```latex
\sum_{t} \min(d_t,\; \ell\, w_t) = r, \qquad a_t = \min(d_t,\; \ell\, w_t)
```

Tenants demanding less than their share get all they ask; the remainder is split among the others by weight.

**M-80 Measuring fairness (Jain's index).** With x\_t = a\_t / (ℓ w\_t) the normalized allocation of each constrained tenant:

```latex
J = \frac{\big(\sum_{t=1}^{n} x_t\big)^2}{n \sum_{t=1}^{n} x_t^2}, \qquad \tfrac{1}{n} \le J \le 1
```

J below the declared minimum ──► the limiter is not enforcing the fairness policy (Integration Contract I-157).

### VII.5 Background work

**M-81 Backfill and replay throttle.** Background work uses only the capacity left after live peak traffic, on our side and on every dependency it touches:

```latex
r_{backfill} \le \min\Big( c\,\mu\,\rho_{max} - \lambda_{peak},\;\; r_{dep} - \lambda_{dep,peak} \Big)
```

If the right side is ≤ 0, the backfill cannot run during peak; schedule it in measured off-peak windows and recompute with that window's λ.

## Part VIII: Quotas, Cost and Time to Exhaustion

Quota and budget alerts are derived from how fast usage grows and how long it takes to act, so an alert always leaves enough time to respond.

### VIII.1 Consumption

**M-90 Usage rate.** Measured per interval Δ (declared) over the window; planning uses the upper quantile, never the mean (M-V3):

```latex
u_q = Q_q\!\left(\frac{U(t+\Delta) - U(t)}{\Delta}\right)
```

**M-91 Time to exhaustion** of quota Q with current usage U:

```latex
T_{exh} = \frac{Q - U}{u_q}
```

### VIII.2 Alert thresholds

**M-92 Threshold from the time needed to act.** T\_act = time needed to raise a quota, add budget or switch degradation mode (DOCUMENTED from the vendor's process or MEASURED from past requests). The alert must fire while at least T\_act remains:

```latex
U_{alert} = Q - u_q\, T_{act}, \qquad \theta_{alert} = \frac{U_{alert}}{Q} = 1 - \frac{u_q\, T_{act}}{Q}
```

If θ\_alert ≤ 0, the quota cannot be operated safely: usage would exhaust it faster than anyone can act. The quota must be raised before go-live.

**M-93 Periodic quotas** (reset at period end t\_end). Alert when projected usage reaches the quota before reset:

```latex
\hat{U}(t_{end}) = U(t) + u_q\,(t_{end} - t) \;\ge\; Q
```

Both M-92 and M-93 run; the earlier alert wins. These replace the percentage thresholds referred to as quota.alert\_thresholds and budget.alert\_thresholds in the Integration Contract.

### VIII.3 Cost

**M-94 Cost per operation.** Over the billable units k of one logical operation (unit prices DOCUMENTED; integer minor units, Integration Contract I-140):

```latex
C_{op} = \sum_k \text{price}_k \times \text{units}_k
```

**M-95 Effective cost with retries.** If the vendor bills failed or repeated attempts (DOCUMENTED), multiply by measured mean attempts (M-51):

```latex
C_{eff} = C_{op}\, E[N]
```

**M-96 Cost per tenant.** Usage-based cost by tenant, plus fixed fees split by a declared allocation key k\_t (Σ k\_t = 1):

```latex
C_t = \sum_{ops \in t} C_{eff} + k_t\, C_{fixed}
```

**M-97 Per-operation call cap** for loops (workflows, agent loops, recursive webhooks). C\_max,op = declared maximum cost one logical operation may incur:

```latex
K_{max} = \left\lfloor \frac{C_{max,op}}{C_{call,max}} \right\rfloor
```

C\_call,max is the most expensive single call the loop can make. Exceeding K\_max stops the operation and raises an alert (Integration Contract IV.5).

## Part IX: Asynchronous Pipelines

Lag is measured as age, never as a message count; throughput, partition counts, drain times and every retention window follow from measured rates and declared recovery procedures.

### IX.1 Lag

**M-100 Consumer lag as age** (direct measurement, no model). For the oldest unprocessed message with event time e\_oldest:

```latex
T_{lag}(t) = t - e_{oldest}(t)
```

Message-count lag divided by throughput is only an estimate and is never used for alerts.

**M-101 Outbox lag** (Structure Contract VII.3). Over unpublished outbox rows:

```latex
T_{outbox}(t) = t - \min_{\text{unpublished rows}} \text{occurred\_at}, \qquad Q_q(T_{outbox}) \le T_{outbox,max}
```

T\_outbox,max is DECLARED; for audit events it is a compliance limit.

### IX.2 Throughput and drain

**M-102 Relay or consumer stability.** μ\_relay measured in a load test:

```latex
\mu_{relay} > \lambda_{events,peak}
```

**M-103 Backlog after an outage** of duration T\_out, and its drain time while new events keep arriving:

```latex
B = \lambda\, T_{out}, \qquad T_{drain} = \frac{B}{r_{drain} - \lambda}
```

r\_drain is bounded by the capacity left downstream (M-81): r\_drain ≤ C\_dep − λ\_dep,live. If r\_drain ≤ λ, the backlog never drains: add capacity or shed work before resuming.

**M-104 Worst-case event age during recovery** (what consumers and projections will see):

```latex
T_{lag,max} = T_{out} + T_{drain}
```

Compare with every declared max\_staleness (M-120) of affected projections; violations are expected incidents and must be covered by the degradation mode.

### IX.3 Partitions

**M-105 Partition count** for a keyed topic. μ\_p = measured produce throughput per partition, μ\_c = measured processing throughput of one consumer instance, g = growth over the planning horizon (declared, from trend). Because changing partitions later is a migration (Integration Contract I-181), size for the horizon:

```latex
P = \left\lceil \max\left( \frac{\lambda_{peak}(1+g)}{\mu_p},\; \frac{\lambda_{peak}(1+g)}{\mu_c} \right) \right\rceil
```

**M-106 Hot keys.** Per-key ordering puts each key on one partition. If the measured peak rate of the busiest key λ\_key,max exceeds what one consumer can process, no partition count helps:

```latex
\lambda_{key,max} \le \mu_c
```

Fail ──► change the ordering key (finer aggregate) or the processing design; this is not a capacity problem.

### IX.4 Retention windows

**M-107 Inbox (deduplication) retention.** Must cover the longest time between a message's first delivery and its last possible redelivery:

```latex
R_{inbox} \ge R_{broker} + T_{dlq,replay,max} + T_{redelivery,max}
```

All three terms DECLARED or DOCUMENTED (broker retention configuration, DLQ procedure, consumer retry policy).

**M-108 Dead-letter retention.** Must outlive the measured time to notice, fix and replay:

```latex
R_{dlq} \ge Q_q(T_{notice}) + Q_q(T_{fix}) + Q_q(T_{replay})
```

The three durations are MEASURED from past incidents; with no history, they are DECLARED with an ADR and replaced by measurements after the first incidents.

### IX.5 Idempotency key lifetime

**M-109 Required key lifetime.** The retry horizon is the longest time from the first attempt to the last attempt that may reuse the key, including pending-confirmation and reconciliation retries:

```latex
K_{req} = T_{retry,horizon} = \max\big( T_{sync\,retries},\; T_{queued\,retries},\; T_{reconciliation\,retry} \big)
```

```latex
K_{vendor} < K_{req} \;\Longrightarrow\; \text{lookup by our reference before any retry after } K_{vendor} \quad (\text{Integration Contract I-43})
```

K\_vendor is DOCUMENTED by the vendor. The same formula sizes our own idempotency store for inbound requests, using the longest client retry horizon stated in our published contract.

### IX.6 Polling and reconciliation

**M-110 Polling interval.** Bounded below by quota and above by staleness. With S\_max = declared maximum staleness, t\_proc = processing time, n\_calls = calls per polling cycle, Q\_share = quota available for polling per period P:

```latex
\frac{n_{calls}\, P}{Q_{share}} \;\le\; \Delta_{poll} \;\le\; S_{max} - Q_q(t_{proc})
```

If the lower bound exceeds the upper bound, polling cannot meet the staleness target within quota: rely on webhooks for freshness and use polling only as the safety net, with S\_max declared for that path.

**M-111 Reconciliation interval.** T\_undetected,max = DECLARED maximum time a discrepancy may go unnoticed:

```latex
\Delta_{reconcile} \le T_{undetected,max} - Q_q(T_{reconcile\,run})
```

## Part X: Time, Credentials, Certificates and Caches

Every tolerance must accept legitimate traffic and reject replays; every overlap must outlast the slowest component that still uses the old value. Both sides of each window are computed.

### X.1 Clocks and signed timestamps

**M-112 Webhook timestamp tolerance.** Lower bound: accept legitimate deliveries. Measure the delivery delay d = t\_arrival − t\_signed on accepted requests; ε\_clock = bound on the clock difference between the vendor and us (our measured drift bound plus the vendor's DOCUMENTED clock accuracy, or measured skew if none is published):

```latex
\tau \ge Q_q(d) + \varepsilon_{clock}
```

Upper bound: a replay is possible for τ after signing, so deduplication must remember an event for at least τ (it does, if M-107 holds), and τ may not exceed the declared replay-exposure limit:

```latex
\tau \le \min\big(R_{inbox},\; \tau_{exposure,max}\big)
```

No τ satisfies both ──► the vendor's delivery delay is too variable for timestamp checks alone: rely on event-ID deduplication with R\_inbox and declare the exposure.

**M-113 Clock drift alert threshold** (Integration Contract I-161). τ\_min = the smallest tolerance used by any verifier in the system (signature windows, token expiry leeway):

```latex
\delta_{alert} \le \tau_{min} - Q_q(d)
```

**M-114 Token refresh time.** With lifetime T\_life, measured refresh duration t\_r and drift bound δ:

```latex
t_{refresh} \le T_{life} - Q_q(t_r) - \delta
```

### X.2 Secret rotation

**M-115 Rotation overlap** (both secret versions valid). It must cover every way an old secret can still be in use. All terms are MEASURED:

```latex
O \ge Q_q(T_{propagate}) + T_{cache} + T_{conn,max} + Q_q(T_{rollout})
```

T\_propagate = secret store to every consumer, T\_cache = secret cache lifetime in clients, T\_conn,max = maximum connection lifetime, T\_rollout = time to restart consumers that read secrets only at startup.

**M-116 Maximum connection lifetime** (Integration Contract I-149), the same inequality solved for the connection term:

```latex
T_{conn,max} \le O - Q_q(T_{propagate}) - T_{cache} - Q_q(T_{rollout})
```

### X.3 Certificates

**M-117 Renewal lead time.** The time needed to replace a certificate before it expires, from measured or DOCUMENTED process durations, plus the declared response time of the owner after an alert:

```latex
L_{renew} \ge Q_q(T_{request}) + Q_q(T_{issue}) + Q_q(T_{approve}) + Q_q(T_{deploy}), \qquad L_{alert} = L_{renew} + T_{respond}
```

For partner certificates outside our control, L\_alert is at least the partner's DOCUMENTED notice period. A second alert fires at L\_renew. These replace certificate.expiry\_alert\_lead\_times.

### X.4 Caches and last-known-good values

**M-118 Cache TTL.** S\_max = DECLARED maximum staleness the business accepts for that data. For permissions, S\_max is the revocation time promised in the security policy:

```latex
TTL \le S_{max} - Q_q(T_{fill})
```

**M-119 Load on the source behind a cache** with measured hit ratio h, and expiry spread with jitter fraction j (declared) to prevent synchronized refills:

```latex
\lambda_{source} = \lambda\,(1 - h), \qquad TTL_i \sim \mathcal{U}\big(TTL\,(1-j),\; TTL\big)
```

Check M-119 at h = 0 as well (cold cache after restart or failover): λ\_source must stay within the source's capacity, or warm-up must be rate-limited.

**M-119a Last-known-good maximum age** for control dependencies (flag service, configuration, secrets; Integration Contract I-172). It cannot exceed the staleness any consumer of that value tolerates:

```latex
A_{lkg} \le \min_{\text{consumers}} S_{max,consumer}
```

## Part XI: Data, Consistency and Recovery

Staleness, recovery point, recovery time and saga deadlines are sums of measured component durations; collision and data-quality checks are exact conditions, not estimates.

### XI.1 Projections

**M-120 Projection staleness.** For a SHARE projection (Structure Contract X-08), staleness is consumer lag (M-100) plus the time to apply an event:

```latex
S_{proj} = T_{lag} + t_{apply}, \qquad Q_q(S_{proj}) \le \text{max\_staleness}
```

max\_staleness is DECLARED per projection. During recovery, use M-104 in place of T\_lag.

### XI.2 Recovery point and recovery time

**M-121 Effective RPO.** With asynchronous replication, the writes at risk in a failover are those not yet replicated. Measured replication lag ℓ over the window:

```latex
RPO_{eff} = \max_{\text{window}} \ell(t) \;\le\; rpo
```

The maximum, not a quantile: a failover can happen at the worst moment.

**M-122 Reconciliation workload after restore or failover** (Integration Contract I-174, I-175). λ\_eff = measured peak rate of operations with external effects; r\_lookup = vendor lookup rate available (M-77):

```latex
N_{rec} = \lambda_{eff}\, RPO_{eff}, \qquad T_{rec} = \frac{N_{rec}}{r_{lookup}}
```

**M-123 Effective RTO** as a sum of measured phase durations from drills:

```latex
RTO_{eff} = Q_q(T_{detect}) + Q_q(T_{decide}) + Q_q(T_{failover}) + T_{rec} + Q_q(T_{verify}) \;\le\; rto
```

If T\_rec alone exceeds the declared rto, the integration cannot resume effects within rto: either raise the lookup rate with the vendor, reduce RPO\_eff, or declare a longer rto.

### XI.3 Sagas

**M-124 Step and saga deadlines.** Each step gets the q\_s-quantile of its measured duration; the saga deadline is the longest path through its step graph. The union bound limits how often a healthy saga is wrongly timed out:

```latex
d_{step} = Q_{q_s}(T_{step}), \qquad D_{saga} = \max_{\text{paths}} \sum_{s \in \text{path}} d_s, \qquad \sum_{s} (1 - q_s) \le f_{false\,timeout}
```

f\_false\_timeout is DECLARED. Compensation gets its own deadline computed the same way over compensation steps.

### XI.4 Identifier collisions

**M-125 Random identifier length.** For n identifiers alive at once (within the retention window) drawn uniformly from 2^b values, the collision probability and the required bits for a declared maximum p\_max are:

```latex
p \approx 1 - \exp\!\left(-\frac{n(n-1)}{2^{\,b+1}}\right), \qquad b \ge \log_2\!\left(\frac{n(n-1)}{-2\ln(1 - p_{max})}\right)
```

Validity: identifiers are uniformly random. Deterministic idempotency keys (Integration Contract I-43) inherit the collision probability of the operation IDs they are built from, so M-125 is applied to those IDs.

### XI.5 Ordering and duplicates

**M-126 Stale-event rule** (exact). An event for aggregate g with version v is applied only if:

```latex
v > v_{stored}(g)
```

**M-127 Duplicate ratio** (monitoring, expected to be non-zero under at-least-once delivery):

```latex
r_{dup} = \frac{\#\{\text{deliveries skipped by the inbox}\}}{\#\{\text{deliveries}\}}
```

A sudden rise in r\_dup is a signal of redelivery storms (consumer rebalancing, broker issues), alerted against its own measured baseline with M-06 bounds.

### XI.6 Data quality for exports

**M-128 Row conservation** (exact; Integration Contract VII.3):

```latex
N_{source} = N_{loaded} + N_{rejected}
```

**M-129 Freshness of a dataset** against its contract's freshness SLO F:

```latex
t_{now} - \max(\text{event time of loaded rows}) \le F
```

**M-129a Null and key checks** (exact, per contract): null rate of each required field = 0; duplicate primary keys = 0; any non-zero result stops publication.

## Part XII: Change-Safety Statistics

Promotion of a shadow, a canary or a deprecation is a statistical decision with a declared risk α; the formulas say how much evidence is enough and when it is not.

### XII.1 Shadow mode promotion (Integration Contract I-22)

DECLARED per change, recorded as shadow.promotion\_criteria: p\_max (highest acceptable mismatch rate), α (risk of promoting wrongly), and the observation window covering at least one full business cycle (M-V2).

**M-130 Promotion rule.** With n compared requests and m mismatches, compute the upper bound p\_U from M-04:

```latex
\text{promote} \iff p_U(m, n, \alpha) \le p_{max} \;\wedge\; \text{every mismatch class has an explanation}
```

**M-131 Evidence required with zero mismatches** (from M-05):

```latex
n_{min} = \left\lceil \frac{\ln \alpha}{\ln(1 - p_{max})} \right\rceil, \qquad t_{min} = \frac{n_{min}}{\lambda_{shadow}}
```

λ\_shadow = measured rate of shadowed requests. If t\_min is longer than the observation window, extend the window; never lower p\_max to fit the schedule.

Mismatches are evaluated per declared class (for example per decision type or per tenant tier) when the classes differ in risk; M-130 must hold in each class separately.

### XII.2 Canary comparison

DECLARED per release: δ\_max (largest acceptable increase in error rate), δ\_L (largest acceptable increase in the latency quantile), α, and the statistical power 1 − β.

**M-132 Error-rate gate.** Using M-07 (or an exact test when error counts are small):

```latex
\text{pass} \iff \Delta_U = (\hat{p}_{canary} - \hat{p}_{base}) + z_{1-\alpha}\sqrt{\frac{\hat{p}_c(1-\hat{p}_c)}{n_c} + \frac{\hat{p}_b(1-\hat{p}_b)}{n_b}} \le \delta_{max}
```

**M-133 Latency gate** (distribution-free, using M-02 on the canary and the empirical baseline quantile):

```latex
\text{pass} \iff x^{canary}_{(r_U)} \le \hat{Q}^{base}_q + \delta_L
```

**M-134 Canary sample size** to detect an increase δ\_max in error rate with power 1 − β (normal approximation; for rare errors use an exact power calculation):

```latex
n_{arm} \ge \frac{\big(z_{1-\alpha} + z_{1-\beta}\big)^2 \big(p_b(1-p_b) + p_c(1-p_c)\big)}{\delta_{max}^2}, \qquad p_c = p_b + \delta_{max}
```

p\_b is the baseline's measured error rate.

**M-135 Canary duration** at traffic share s:

```latex
t_{canary} = \max\left( \frac{n_{arm}}{s\, \lambda},\; T_{business\,cycle} \right)
```

A canary that ends before it has n\_arm requests has not passed; it has not been tested.

### XII.3 Deprecation windows (Integration Contract I-33, I-105)

**M-136 Zero-usage period.** A consumer that calls rarely looks like zero usage between calls. Over an observation window at least one business cycle long, let G\_c be the longest measured gap between consecutive calls of consumer c:

```latex
Z = \texttt{deprecation.zero\_usage\_period} \ge \max_{c} G_c
```

Consumers that called the old version only once or never in the window are contacted directly; a measurement cannot prove they are gone.

**M-137 Minimum support window** after the new version is generally available, from each registered consumer's DOCUMENTED release cycle R\_c and MEASURED deploy lead time:

```latex
W_{support} = \texttt{deprecation.min\_support\_window} \ge \max_{c}\Big( R_c + Q_q(T_{deploy,c}) \Big)
```

**M-138 Brownout exposure.** A brownout of duration t\_b on the old version affects at most:

```latex
N_{affected} = \lambda_{old}\, t_b \le N_{affected,max}
```

N\_affected,max is DECLARED; t\_b is derived from it.

## Part XIII: Review, Exercise, Waiver and Retention Intervals

Governance intervals are not calendar habits; each is the longest time a control can stay broken before someone must notice, tightened by how often past reviews actually found problems.

### XIII.1 Periodic reviews and game days

**M-140 Interval from tolerated undetected time.** T\_undet,max = DECLARED longest time the risk owner accepts a degraded control going unnoticed:

```latex
I \le T_{undet,max}
```

**M-141 Interval from measured finding rate.** If past reviews of this kind, run at interval I\_prev, produced k findings over m reviews, findings accumulate at rate φ. E\_max = DECLARED maximum number of unaddressed findings tolerated between reviews:

```latex
\varphi = \frac{k}{m\, I_{prev}}, \qquad I \le \frac{E_{max}}{\varphi}
```

**M-142 Applied interval.** The tighter of the two, and an immediate review after any trigger event (a MAJOR change to the integration, a vendor API version change, an incident involving it):

```latex
I = \min\left( T_{undet,max},\; \frac{E_{max}}{\varphi} \right)
```

This single rule produces review.integration\_interval, review.permission\_interval and gameday.interval, each from its own inputs. With no history (m = 0), only M-140 applies until the first reviews produce data.

### XIII.2 Unused permissions

**M-143 Removal threshold.** A permission is unused only if it has not been exercised for longer than its longest legitimate gap G\_perm, measured over a window of at least one business cycle (same reasoning as M-136):

```latex
t_{since\,last\,use} > G_{perm} \;\Longrightarrow\; \text{remove}
```

### XIII.3 Waivers and break-glass

**M-144 Waiver duration** for a rule class, from the measured time to fix violations of that class (T\_fix), and the DECLARED maximum risk-acceptance period T\_risk for that class:

```latex
\texttt{policy.waiver.max\_duration} = \min\big( Q_q(T_{fix}),\; T_{risk} \big), \qquad \texttt{max\_renewals} = \left\lfloor \frac{T_{risk}}{\texttt{max\_duration}} \right\rfloor - 1
```

**M-145 Break-glass follow-up deadline.** No longer than the tolerated undetected time of the control that was bypassed:

```latex
\texttt{policy.break\_glass.follow\_up\_deadline} \le T_{undet,max}(\text{bypassed control})
```

### XIII.4 Registry and evidence retention

**M-146 Retired registry entries and evidence.** Kept for as long as anything that could be asked about them still exists or is legally required:

```latex
\texttt{registry.retired\_retention} \ge \max\big( R_{audit,legal},\; \max_{\text{copies}} R_{data\,copy} \big)
```

R\_audit,legal is DOCUMENTED from the applicable regulation or contract; R\_data copy is each data copy's retention listed in the registry (Integration Contract I-75).

## Part XIV: Measurement Records and Recompute Triggers

Every parameter value in `integration-policy.yml` or `integrations.yml` is backed by a measurement record that lets CI recompute it; a value CI cannot reproduce from its record fails the build.

### XIV.1 Record schema (M-S1, MUST)

```yaml
# measurements/{integration-id}/{parameter}.yml
parameter: <key from Integration Contract Part 0.6 or Part XV of this document>
scope: <policy | integration-id | route | topic | projection>
formula: <M-xx>
value: <computed>                 # written by the pipeline, never by hand
unit: <s | s^-1 | B | minor-units | ratio>
rounding: <up | down>             # M-R4, with the reason
inputs:
  - symbol: <as written in the formula>
    kind: <MEASURED | DOCUMENTED | DECLARED>
    value: <number + unit>
    # MEASURED only
    query: <exact query or link to it>
    window: { start: <timestamp>, end: <timestamp>, resolution: <s> }
    sample_size: <n>
    checks: { M-03: <pass | fail>, M-08: <pass | fail>, M-V6: <pass | n/a> }
    # DOCUMENTED only
    source_url: <link>
    retrieved: <date>
    # DECLARED only
    adr: <link>
    owner: <team>
    decided: <date>
    tolerance: <relative change that triggers recompute (M-S3)>
validity_conditions:              # M-R3: each condition of the formula, with evidence
  - condition: <text from the formula>
    evidence: <link>
    holds: <true | false>
computed_at: <timestamp>
computed_by: <pipeline run id>
```

### XIV.2 Pipeline (M-S2, MUST)

```text
DECLARED / DOCUMENTED inputs ──┐
                               ├──► measurement pipeline (scheduled + on trigger)
MEASURED inputs (queries) ─────┘          │
                                          ├── 1  run queries over the declared windows
                                          ├── 2  run checks: M-03, M-08, M-V6, validity conditions
                                          │      └── any check fails ──► STOP: keep the old value, alert owner
                                          ├── 3  evaluate the formula, apply rounding (M-R4)
                                          ├── 4  write the record with value and evidence
                                          └── 5  open a PR that updates the parameter value
                                                 └── two-person rule applies (Integration Contract 0.5)
CI on every PR
├── recompute every changed parameter from its record
├── recomputed value ≠ declared value ──► FAIL
└── referenced parameter without a record ──► FAIL
```

### XIV.3 Recompute triggers (M-S3, MUST)

A parameter is recomputed when any of these happens:

```text
TRIGGER                                                         EXAMPLE OF INPUT AFFECTED
├── an input drifts beyond its tolerance ε_x:  |x_now − x_used| / x_used > ε_x
│                                                               latency quantile, peak rate, error rate
├── a dependency's version, plan or limits change               vendor API version, quota, SLA
├── our capacity changes                                        replica limits, instance type, pool size
├── a DECLARED input changes                                    SLO target, risk tolerance, max staleness
├── an incident shows the parameter was wrong                   timeout cut healthy calls, alert fired late
└── the review interval from M-142 elapses
```

Drift is monitored continuously for every MEASURED input; the drift check itself uses the M-06 interval, so noise does not trigger recomputation.

## Part XV: Structure Contract 3.0 Parameters

The Structure Contract still contains fixed numbers (three retry attempts, a 10% retry budget, a dual-publish window of two releases or 30 days, an ASK depth of 2). This part replaces each fixed value with its formula, or, where the number is a structural rule rather than a tuning value, gives the check that proves a design stays inside it.

### XV.1 Fixed values superseded by formulas

| Structure Contract rule | Fixed value in 3.0 | Replaced by |
| --- | --- | --- |
| R-01 retry rules | at most 3 attempts | a\* from M-55, subject to M-53 and M-56 |
| R-01 retry rules | retries ≤ 10% of calls | r from M-58 |
| R-01 decorator order | — | unchanged; per-layer values from M-42 (timeout), M-61 to M-63 (breaker), M-65 (bulkhead) |
| R-02 timeouts | none fixed | M-42, M-45, M-46 |
| X-07 event versions | dual-publish two releases or 30 days | M-153 |
| VII.2 migrations | lock\_timeout, statement\_timeout set | M-46, M-152 |
| VII.3 outbox | lag alert threshold | M-101 with declared T\_outbox,max |
| VII.4 inbox | retention exceeds redelivery window | M-107 |
| VII.8 caches | TTL mandatory | M-118, M-119 |
| VIII.2 tracing | head sampling by default | M-150 |
| X-08 projections | max\_staleness declared | verified by M-120 |

### XV.2 Observability volume

**M-150 Trace sampling rate** from a declared storage or cost budget V (bytes per second), measured spans per request k\_s and bytes per span β\_s:

```latex
s_{head} = \min\left(1,\; \frac{V - V_{tail}}{\lambda\, k_s\, \beta_s}\right)
```

V\_tail = measured volume of traces always kept (errors and slow requests). If V ≤ V\_tail, the budget cannot even hold error traces: raise V or reduce k\_s.

**M-151 Metric series cardinality.** For a metric with labels ℓ₁…ℓ\_m, each with measured distinct-value count |ℓ\_i|, the worst-case series count must fit the declared series budget N\_series:

```latex
\prod_{i=1}^{m} |\ell_i| \le N_{series}
```

A label whose distinct count grows with users, requests or IDs fails this by construction and is forbidden as a metric label (Structure Contract O-01: bounded cardinality).

### XV.3 Migrations (expand / migrate / contract)

**M-152 Earliest contract release.** The old shape may be removed only after the backfill has finished and been verified. With N\_rows to backfill and the throttle from M-81:

```latex
T_{bf} = \frac{N_{rows}}{r_{backfill}}, \qquad t_{contract} \ge t_{expand} + T_{bf} + Q_q(T_{verify}) + W_{support}
```

W\_support from M-137 ensures every reader has moved before the column or field disappears.

### XV.4 Event version overlap

**M-153 Dual-publish window** for event version v → v+1 (replaces "two releases or 30 days"). It must cover every consumer's migration and every place an old-version event can still be replayed from:

```latex
W_{dual} \ge \max\Big( \max_{c \in \text{consumers}} W_{support,c},\;\; R_{topic} + R_{dlq} \Big)
```

W\_support,c from M-137, R\_topic = retention of the topic carrying version v, R\_dlq from M-108. Integration Contract I-154 then keeps v readable until all old events have left those stores.

### XV.5 Synchronous chains and fan-out

**M-154 ASK chain check.** The Structure Contract caps ASK depth at 2 as a structural rule; that cap stays. Every chain within it must still pass the availability floor (M-18) and the latency budget (M-41):

```latex
1 - \sum_{j=1}^{k} (1 - A_{L,j}) \ge S \quad\wedge\quad \sum_{j=1}^{k} Q_{q_j}(L_j) \le D \quad\wedge\quad \sum_{j=1}^{k}(1 - q_j) \le 1 - S_L
```

**M-155 Parallel fan-out of F calls** (Structure Contract III.5 bounds fan-out). The request waits for the slowest of F calls. By the union bound, with per-call latency quantile q\_call:

```latex
\Pr\Big[\max_{i \le F} L_i > Q_{q_{call}}(L)\Big] \le F\,(1 - q_{call}) \quad\Longrightarrow\quad q_{call} \ge 1 - \frac{1 - q_{route}}{F}
```

The offered load is λ·F. As F grows, the per-call quantile needed approaches 1; the declared maximum fan-out is the largest F for which Q\_(q\_call)(L) still fits the hop budget.

### XV.6 Ingress rate limits

**M-156 Coarse per-source limit** (middleware step 5). It must not block legitimate sources and must not let one source take more than its share. With measured legitimate per-source peak rates and the fair share from M-79:

```latex
Q_{q}\big(\lambda_{source}^{legit}\big) \le r_{source} \le a_{source}^{fair}
```

If the left side exceeds the right side, legitimate heavy sources exceed their fair share: they need their own declared weight (M-79), not a looser global limit.

### XV.7 Lifecycle timing

**M-157 Stop deadline** of a lifecycle (Structure Contract L-04). It must allow in-flight work to finish and offsets to commit, and must fit within the orchestrator's termination grace period T\_grace (DOCUMENTED from the deployment configuration) minus any pre-stop delay:

```latex
Q_q(T_{inflight}) + Q_q(T_{commit}) \;\le\; T_{stop} \;\le\; T_{grace} - T_{prestop}
```

If the left side exceeds the right, raise T\_grace or reduce in-flight work per instance (smaller batches).

**M-158 Leader lease** for singleton lifecycles (schedulers). The lease must survive a slow renewal and clock drift; failover takes up to one lease duration:

```latex
T_{lease} \ge T_{renew} + Q_q(t_{renew\,call}) + \delta_{clock} + Q_q(t_{pause}), \qquad T_{failover} \le T_{lease}
```

t\_pause = measured longest process pause (garbage collection, CPU throttling). Leases do not prevent split brain on their own; fencing tokens are still required (Integration Contract I-150).

## Appendix: Parameter Index and Declared Inputs

Every parameter key used by either contract maps to a formula here, and every policy decision those formulas need is listed once, so nothing is left to be guessed.

### A.1 Parameter → formula

| Parameter key | Contract reference | Formula |
| --- | --- | --- |
| route.deadline, budget.{hop} | Integration 0.6, IX.5 | M-40, M-41 |
| timeout.connect, timeout.request | Integration I-04; Structure R-02 | M-42, M-43, M-45 |
| statement\_timeout, lock\_timeout | Structure VII.2 | M-46 |
| retry.max\_attempts | Integration I-14; Structure R-01 | M-53, M-55, M-56 |
| retry.backoff (β₀, β\_max) | Integration I-14 | M-54, M-56 |
| retry.budget\_ratio | Integration I-14; Structure R-01 | M-58 |
| hedge delay, hedge budget | Integration III.5 | M-47 |
| breaker threshold, window, open time, probes | Structure R-01 | M-60 to M-63 |
| bulkhead limit | Integration IX.3 | M-64 to M-66 |
| connection pool size | Integration VI.8 | M-67, M-68 |
| instance count, headroom | Integration XI.1 (load tests) | M-70 to M-73 |
| limits.rps, limits.burst | Integration I-13, I-44 | M-76, M-77, M-78 |
| limits.tenant\_share | Integration I-157 | M-79, M-80 |
| backfill and replay rate | Integration I-73 | M-81 |
| quota.alert\_thresholds, budget.alert\_thresholds | Integration I-44 | M-90 to M-93 |
| budget.monthly, per-operation call cap | Integration I-44 | M-94 to M-97 |
| outbox lag limit | Structure VII.3 | M-101 |
| drain rate, recovery lag | Integration IX.6 | M-102 to M-104 |
| partition count | Integration I-181 | M-105, M-106 |
| inbox.retention | Structure VII.4 | M-107 |
| dlq.retention | Integration I-154 | M-108 |
| vendor.idempotency\_key\_lifetime, our idempotency store | Integration I-43; Structure VI.1 | M-109 |
| polling interval | Integration I-45 | M-110 |
| reconciliation interval | Integration I-45 | M-111 |
| webhook.timestamp\_tolerance | Integration I-51 | M-112 |
| clock.max\_drift | Integration I-161 | M-113 |
| token refresh time | Integration VIII.2 | M-114 |
| secret.rotation\_overlap | Integration I-83, I-149 | M-115 |
| connection max lifetime | Integration I-149 | M-116 |
| certificate.expiry\_alert\_lead\_times | Integration I-148 | M-117 |
| cache TTL | Structure VII.8 | M-118, M-119 |
| cache.last\_known\_good\_max\_age | Integration I-172 | M-119a |
| max\_staleness (projections) | Structure X-08 | M-120 |
| rpo, rto | Integration I-175 | M-121 to M-123 |
| saga.deadline, saga.step\_deadline | Integration I-151 | M-124 |
| identifier length | Integration I-43 | M-125 |
| slo.success, slo.latency | Integration I-121 | M-10 to M-16a, M-29, M-30 |
| burn-rate alert thresholds and windows | Integration I-121 | M-23 to M-28 |
| shadow.promotion\_criteria | Integration I-22 | M-130, M-131 |
| canary gates and duration | Integration X.5 | M-132 to M-135 |
| deprecation.zero\_usage\_period | Integration I-33, I-105 | M-136 |
| deprecation.min\_support\_window | Integration I-33 | M-137 |
| brownout duration | Integration X.6 | M-138 |
| review.integration\_interval, review.permission\_interval, gameday.interval | Integration I-82, I-114, I-124 | M-140 to M-142 |
| unused-permission threshold | Integration I-82 | M-143 |
| policy.waiver.max\_duration, max\_renewals | Integration 0.5 | M-144 |
| policy.break\_glass.follow\_up\_deadline | Integration 0.5 | M-145 |
| registry.retired\_retention | Integration I-131 | M-146 |
| trace sampling rate | Structure VIII.2 | M-150 |
| metric label set | Structure VIII.2 | M-151 |
| earliest contract release of a migration | Structure VII.2 | M-152 |
| event dual-publish window | Structure X-07 | M-153 |
| ASK chain validity | Structure X-06 | M-154 |
| maximum fan-out | Structure III.5 | M-155 |
| per-source ingress limit | Structure VI.1 | M-156 |
| lifecycle stop deadline | Structure L-04 | M-157 |
| leader lease duration | Structure L-04 | M-158 |
| broker.max\_message\_bytes, k8s.max\_object\_bytes | Integration I-180, I-166 | read from configuration; no formula |

### A.2 Declared inputs register

These are the only values the organization chooses; everything else is measured, documented or computed. Each needs an ADR, an owner and a date (M-R2).

| Declared input | Meaning | Used by |
| --- | --- | --- |
| S, S\_L, T (latency target) | Availability and latency SLO targets per route | M-16, M-20 to M-29, M-41 |
| u\_i | Share of the unavailability budget given to dependency i | M-16a |
| u\_t | Error share a timeout may cause | M-42 |
| q, q\_s, q\_r, q\_c, q\_h | Quantiles used for budgets, gates, recovery, concurrency, hedging | Parts IV to VI |
| α, α\_trip, α\_close, β | Accepted risks of a wrong decision, false trip, false close; power | M-02, M-04, M-61, M-63, M-130 to M-135 |
| k, k\_min | Minimum tail observations; minimum bad requests in an error budget | M-03, M-22 |
| ε, ε\_x | Stationarity tolerance; drift tolerance per input | M-08, M-17, M-S3 |
| P, f\_alert, w\_L, k (windows) | SLO period, alert budget fractions and windows | M-24 to M-28 |
| t\_det | Maximum time to detect a failing dependency | M-28, M-60 |
| r\_s,min | Minimum retry recovery rate worth retrying for | M-53 |
| g | Traffic growth over the planning horizon (from trend) | M-72, M-105 |
| w\_t | Tenant weights | M-79 |
| J\_min | Minimum fairness index | M-80 |
| C\_max,op | Maximum cost of one logical operation | M-97 |
| T\_outbox,max | Maximum outbox lag (compliance for audit events) | M-101 |
| S\_max, max\_staleness | Business tolerance for stale data, per data type and projection | M-110, M-118, M-120 |
| T\_undetected,max | Longest tolerated undetected discrepancy or broken control | M-111, M-140, M-145 |
| τ\_exposure,max | Longest tolerated replay exposure | M-112 |
| rpo, rto | Recovery objectives | M-121, M-123 |
| f\_false\_timeout | Tolerated fraction of healthy sagas wrongly timed out | M-124 |
| p\_max (collisions) | Tolerated identifier collision probability | M-125 |
| p\_max, δ\_max, δ\_L | Shadow mismatch limit; canary error and latency limits | M-130 to M-133 |
| N\_affected,max | Calls a brownout may affect | M-138 |
| E\_max | Unaddressed findings tolerated between reviews | M-141 |
| T\_risk | Maximum risk-acceptance period per rule class | M-144 |
| V, N\_series | Trace volume budget; metric series budget | M-150, M-151 |
| precision of histogram buckets | Relative bucket width for quantiles in use | Part 0.4 |

### A.3 Symbol glossary

Symbols are defined in Part 0.1. Subscripts name the thing measured (L\_j is the latency of hop j; λ\_dep is the arrival rate at a dependency). A symbol with subscript L (A\_L) is a lower confidence bound; with subscript U (p\_U) an upper confidence bound; with a hat (Â, Q̂) a point estimate from data.
