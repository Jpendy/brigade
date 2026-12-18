# Context

Level 1: Brigade as one box, and who uses it. Click a box to open its page.

```mermaid
flowchart TB
    customer(["Customer<br/><small>Browses menus and places orders</small>"])
    restaurant(["Restaurant<br/><small>Sells food through Brigade (later: manages its menu, accepts orders)</small>"])
    courier(["Courier<br/><small>Delivers orders (later)</small>"])
    brigade["Brigade<br/><small>Food delivery platform</small>"]

    customer -- "Browses menus, places orders<br/>(gRPC or JSON over HTTPS)" --> brigade
    restaurant -. "Later" .-> brigade
    courier -. "Later" .-> brigade

    click customer "../people/#customer" "Customer"
    click restaurant "../people/#restaurant" "Restaurant"
    click courier "../people/#courier" "Courier"
    click brigade "../containers/" "Brigade's containers"

    classDef person fill:#08427b,stroke:#052e56,color:#fff
    classDef system fill:#1168bd,stroke:#0b4884,color:#fff
    class customer,restaurant,courier person
    class brigade system
```

| Box | Page |
|---|---|
| Customer, Restaurant, Courier | [People](people.md) |
| Brigade | [Containers](containers.md) |

**Outside systems:** none yet. The roadmap's money phase adds a payment provider (a fake one, then Stripe test mode),
and later phases add maps and ETA services. Each appears here when it lands.
