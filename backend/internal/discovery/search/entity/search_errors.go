package entity

import "errors"

// ErrSearchUnavailable marks a search-engine failure (Elasticsearch
// transport/server error, or the Users index never bootstrapped). The
// delivery layer maps it to a structured 503 SEARCH_UNAVAILABLE. It must
// never be collapsed into an empty result set and must never trigger a
// SQL fallback — Search has exactly one text-matching authority.
var ErrSearchUnavailable = errors.New("search engine unavailable")

// ErrQueryTooBroad marks a query whose candidate set exceeds the
// request safety bound (searchUsersMaxCandidateScan). The delivery layer
// maps it to a structured 400 QUERY_TOO_BROAD. It exists so the exact
// eligible-[total] contract can never be answered with a partial count:
// an over-broad query fails loudly instead of lying.
var ErrQueryTooBroad = errors.New("search query too broad")
