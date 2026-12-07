# Highlight queries

Copied unchanged from Helix (`runtime/queries/<lang>/highlights.scm`),
which is under the Mozilla Public License 2.0; some queries are derived
from nvim-treesitter. Capture names are Helix's scopes, so any Helix theme
styles them as it does there.

A query that starts with `; inherits: a,b` is those languages' queries
first, then its own: the later a pattern is, the higher its precedence.
