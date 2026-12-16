# Components (fixture)

Domain `beta` has no page, row or box; `ghost` has a row but is no domain. Two diagram links are broken.

```mermaid
flowchart TB
    a["alpha"]
    click a "../alpha/" "fine"
    click b "../missing/" "no such page"
    click c "../people/#customer" "fine, with an anchor"
    click d "../people/#nobody" "no such heading"
    click e "https://example.com" "off the site, not checked"
    click f "../" "fine, the index page"
    click g "#components-fixture" "fine, a heading on this page"
```

## Domains

| Domain | Page |
|---|---|
| `alpha` | [Alpha](alpha.md) |
| `ghost` | none |
