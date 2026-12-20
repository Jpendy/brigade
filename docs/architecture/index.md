# Architecture

Brigade's architecture is drawn with the [C4 model](https://c4model.com): the same system at three zoom levels, each
box opening a page about that piece. The diagrams are Mermaid in this folder's Markdown, so GitHub draws them too, and
they change in the same PR as the design they show.

| Level | Shows | Page |
|---|---|---|
| 1. Context | Brigade as one box, the people who use it and the outside systems it talks to | [Context](context.md) |
| 2. Containers | The things that run: services and data stores, and how they talk | [Containers](containers.md) |
| 3. Components | Inside the core service: each domain and its layers | [Components](components.md) |

The diagrams show what exists on `main`. What comes next, and in which phase, is in the [roadmap](../roadmap.md).
How a request moves through the pieces is in the flows: [placing an order](flows/place-order.md),
[logging in](flows/log-in.md) and [calling the API](flows/call-the-api.md).
Why each piece is shaped the way it is lives in the [decisions](../adr/0001-how-we-build.md).
