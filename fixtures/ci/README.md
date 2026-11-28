CI replay subset: one recorded incident per fault class, from `chaos smoke`
(seeds 1000-1007, disjoint from the dataset's 10000+ seeds, so CI never
touches the dev or held-out sets). Labels live in `labels/ci.jsonl`, never
inside the fixture tree (ADR-005). Verify with:

    bin/lantern fixtures verify --labels labels/ci.jsonl fixtures/ci
