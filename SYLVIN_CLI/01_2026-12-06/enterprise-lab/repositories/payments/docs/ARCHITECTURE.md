# Architecture — payments

Fictional C4-inspired container diagram; source of intended architecture, not proof of deployment.

~~~mermaid
flowchart LR
    Client[Customer channel] --> A[clearing-gateway]
    subgraph Squad["Payments Operations"]
      A --> B[payment-processor]
      B --> C[(settlement-ledger)]
    end
    B --> D[external-bank]
    D --> B
    B --> M[Event mesh]
    C --> M
    M --> O[Analytics]
~~~

The squad owns clearing-gateway, payment-processor, settlement-ledger. external-bank belongs to Bank Integration. An ACCEPTED event is not terminal success; COMPLETED plus consistent ledger is necessary. A timeout can recover by later successful processing. A linked incident is not proof of same cause. Deployment metadata and logs take precedence over branch names for observed runtime. See architecture.json for machine-readable graph.
