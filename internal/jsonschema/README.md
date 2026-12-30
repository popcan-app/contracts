# internal/jsonschema

Checks JSON against the part of JSON Schema that the documents of `calls` and `publicapi` use, and refuses any other keyword,
so that a rule nobody checks cannot slip in. For tests of this module; not a general validator and not for untrusted
schemas.

`New(raw)` reads a document, `At("#/…")` picks a definition of it, `Definition` returns one, `Check(raw)` checks a value.
