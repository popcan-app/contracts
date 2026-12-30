# reader

How `bundle` (and with it `export`) and `publicapi` decode what an edge serves, `tickets` what was sealed, and `speech` its messages and its offer. `Unmarshal(raw, v)` is `encoding/json/v2`, which
skips unknown fields, matches names in exact case and refuses a key given twice, invalid UTF-8 and trailing data, and then
checks that every required field is there at every level.

- A field is required when its `json` tag has no `omitempty` or `omitzero`. A missing one, or `null` in its place, is a
  `*MissingError` naming the path without indexes and map keys (`models.list.prices.input`). Only a list may be `null`.
- It is for exported struct types whose fields all have a `json` tag. Types with an encoding of their own (`time.Time`, bytes)
  are not looked into.
- Values are not checked, and the caller caps the size first. Errors never carry a value.

Hostile input reaches it through the fuzz targets of the packages that use it.
