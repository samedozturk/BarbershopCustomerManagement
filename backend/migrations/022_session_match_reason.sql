ALTER TABLE service_sessions ADD COLUMN match_reason TEXT
    CHECK (match_reason IN ('strong', 'ambiguous', 'no_match', 'insufficient_samples', 'match_unavailable'));
