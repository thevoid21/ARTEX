-- status_note: why an operator set the finding's triage status (for example why
-- it was marked duplicate). It is free text typed in the UI, mirrored onto the
-- finding's exploration node payload so agents see it when they read the
-- finding, and quoted in the RSI lesson written for a dismissed finding.
-- Changing the status clears it, so a reason never outlives the verdict it
-- explained.
ALTER TABLE findings ADD COLUMN IF NOT EXISTS status_note TEXT NOT NULL DEFAULT '';
