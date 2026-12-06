# Architecture — orders

Fictional C4-inspired container diagram; source of intended architecture, not proof of deployment.

~~~mermaid
flowchart LR
    Client[Customer channel] --> A[order-gateway]
    subgraph Squad["Order Operations"]
      A --> B[order-processor]
      B --> C[(order-ledger)]
    end
    B --> D[external-carrier]
    D --> B
    B --> M[Event mesh]
    C --> M
    M --> O[Analytics]
~~~

The squad owns order-gateway, order-processor, order-ledger. external-carrier belongs to Carrier Integration. An ACCEPTED event is not terminal success; COMPLETED plus consistent ledger is necessary. A timeout can recover by later successful processing. A linked incident is not proof of same cause. Deployment metadata and logs take precedence over branch names for observed runtime. See architecture.json for machine-readable graph.
