```
COST COMPARISON (2-YEAR VIEW)
Date: ________   Prepared by: ________
│
├── A. COST OF DOING NOTHING (current duplication)
│   ├── Hours/month maintaining duplicated code: ______
│   ├── Hours/month fixing inconsistency bugs: ______
│   ├── Incidents/year from inconsistency × avg cost: ___ × ___ = ___
│   ├── New-service setup time today: ______ days × services/year ___
│   └── 2-year total: ______
│
├── B. COST OF CHEAPER OPTION (template + thin library)
│   ├── Build effort: ______ engineer-weeks
│   ├── Ongoing upkeep: ______ hours/month
│   └── 2-year total: ______
│
├── C. COST OF RUNTIME
│   ├── Build (or adopt + integrate): ______ engineer-weeks
│   ├── Ongoing team: ______ engineers × ______ cost
│   ├── On-call burden: ______ hours/month
│   ├── Infrastructure (sidecar CPU/mem × pods): ______ /month
│   ├── Migration effort across services: ______ engineer-weeks
│   ├── Training / docs: ______
│   └── 2-year total: ______
│
├── D. COMPARISON
│   ├── A vs B vs C: ______ / ______ / ______
│   ├── Break-even point for C: month ______
│   └── Non-cost benefits (security, consistency): __________________
│
└── DECISION: [ ] A  [ ] B  [ ] C   Reason: _________________________

```