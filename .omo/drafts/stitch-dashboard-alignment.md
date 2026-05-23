# Draft: Stitch Dashboard Alignment

## Requirements (confirmed)
- Review the Stitch project to make sure it aligns with what the dashboard should look like.
- Use `docs/PRD.md` and `.omo/plans/baby-insight-monitoring-platform.md` as product/context references.

## Technical Decisions
- Current execution plan says slice one does **not** build Next.js; dashboard work is therefore design/product direction for a later/admin surface, not part of the first implementation slice unless the plan is changed.
- Stitch project found: `projects/979560917946735900` titled “Baby Insight Dashboard”.

## Research Findings
- Stitch project design system: “Lullaby & Light”, light mode, Plus Jakarta Sans, soft mint/lavender/warm bone palette, rounded tactile cards, low-stimulation parent-friendly tone.
- Visible Stitch screens: “Dashboard with Monitor & Activity Timeline”, “Predictive Analytics Refined”, “Feeding & Sleep Logs”, “Growth & Development”.
- PRD requires tracking feeds/diapers/sleep/fussiness/interventions/environment, reminders, event detection, multimodal classification, parent feedback, deterministic safety, and privacy-first/local-first behavior.
- Current first-slice plan centers iMessage/Hermes, local upload/review links, Go backend, Postgres/MinIO, stub inference, and no Next.js dashboard in slice one.
- Screen “Dashboard with Monitor & Activity Timeline”: strong visual/product fit for eventual full dashboard; includes live monitor, snapshot, quick logging, cry events, daily timeline, and last feed/sleep/diaper cards.
- Screen “Feeding & Sleep Logs”: strong MVP feature fit for feeds/sleep/diapers; timeline/log feed and quick add pattern align with tracking/reminders.
- Screen “Predictive Analytics Refined”: visually aligned but copy is too confident for current safety model in places (`Next Cry Prediction`, `Predictive Health Trends`, specific settled-time prediction, growth-spurt inference).
- Screen “Growth & Development”: visually polished but mostly beyond current MVP; WHO/CDC/percentile/“within normal range” content creates medical/clinical interpretation risk.

## Open Questions
- Is this Stitch dashboard intended as a future full parent dashboard, a local admin/testing dashboard, or visual inspiration only?
- Should the dashboard emphasize “monitoring/live status” or “review/action history” given iMessage is the primary parent interface?
- Should dashboard designs be revised now to match the iMessage-first slice, or preserved as later-phase product vision?

## Scope Boundaries
- INCLUDE: non-mutating design alignment review and recommendations.
- EXCLUDE: editing Stitch screens unless explicitly requested after alignment decisions.
