```
SCOPE CONTROL
Version: ______   Owner: ________
│
├── 1. V1 SCOPE (one concern only)
│   ├── The single concern: ______________________________________
│   ├── Why this one first (most duplication / most incidents): ____
│   └── Done when: _______________________________________________
│
├── 2. EXPLICITLY NOT IN V1
│   ├── ____________________________   revisit after: ________
│   ├── ____________________________   revisit after: ________
│   └── ____________________________   revisit after: ________
│
├── 3. FEATURE REQUEST INTAKE (per request)
│   ├── Request: _________________   Requested by: ____________
│   ├── Used by ≥ 3 services? [ ] Yes  [ ] No
│   ├── Can the escape hatch handle it instead? [ ] Yes  [ ] No
│   ├── Adds protocol surface? [ ] Yes  [ ] No
│   ├── Cost to build + maintain: _______________________________
│   └── Decision: [ ] Accept  [ ] Defer  [ ] Reject   Reason: _____
│
└── 4. SCOPE HEALTH (review monthly)
    ├── Features added this month: ___   Removed: ___
    ├── Features with < 2 users: ______________________________
    └── [ ] V1 shipped before any V2 work started
```