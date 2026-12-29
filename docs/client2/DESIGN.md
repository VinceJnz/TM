# Client2 design reference

[Open the preview](../../client2/mockups/index.html) · [Design system](../../client2/mockups/trip-manager.html#start=guide&role=sysadmin) · [Feature catalogue](../../client2/mockups/trip-manager.html#start=roadmap&role=sysadmin) · [Release plan](ROADMAP.md)

Open `client2/mockups/index.html` in a browser and choose **Design system** under **Start screen**. Keep the two JavaScript files beside the mockup and the stylesheet in the sibling `design-system` directory. Use the toolbar to change screen size, appearance and access. All data is fictional. Reloading clears the session, so download any catalogue review notes first.

The HTML examples establish appearance and behaviour for review. The production application will use the [agreed Vue and Vuetify stack](../../ARCHITECTURE.md#client2-web-application). The examples exercise local interactions without calling the API. They cannot verify real permissions, financial outcomes or accessibility compliance.

## Layout and identity

Use alpine illustrations for club identity and orientation. Reserve the main content area for the next task, dates, availability and clear prices. Keep the signed-in account menu, workspace switcher and current destination consistent across member and administration pages. Prioritise discovering events and managing bookings for members. Give administrators direct access to lists, filters and related editors. Show system tools only when the required capabilities are present.

| Preview width | Expected behaviour |
|---|---|
| 1200 px | Collapsible side navigation. Use adjacent panels for a record and its review or summary where space permits. |
| 768 px | Compact rail and tighter rows. Allow controls and secondary text to wrap. |
| 390 px | Single column, menu toggle and bottom shortcuts. Keep the principal action and context visible. |
| 320 px | Stack labels, filters and actions. Long names, prices and error text must remain legible without page-wide horizontal scrolling. |

The mockup uses container queries. The rail narrows at 920 px and gives way to mobile navigation at 760 px. Choose component breakpoints by available space. Keep one logical reading order throughout. Full trip information opens in a separate tab. If the browser blocks the Close action, the page explains how to close the tab manually.

## Live examples

| Section | What to inspect | Production direction |
|---|---|---|
| Foundations | Switch light and dark schemes. Compare surface, text, border and action colours. | Map published Appearance values to Vuetify theme settings and CSS variables. Preserve a readable built-in fallback. |
| Controls | Compare the primary action, secondary actions, disabled publish, destructive confirmation and status labels. | Use shared button and chip defaults. Name icon actions. State why a required action is unavailable. |
| Forms | Submit an empty trip name, correct it and reset. Try participant search by keyboard. | Use associated labels and errors, focus the first invalid field and preserve other values. Keep the selected account ID separate from its display text. |
| Patterns | Expand the participant example. Compare a table with cards at phone width. | Use a disclosure for related records, plain rows for individual records and independent edit actions. Keep identifying fields visible on narrow screens. |
| Navigation | Switch workspace, collapse the rail, open search and follow a breadcrumb. | Use a shared app bar, drawer and responsive navigation with Vue Router. Preserve list filters when returning from details. |
| Feedback | Compare loading, empty, success, warning, error, conflict and offline states. Open and dismiss a confirmation. | Announce outcomes once. Preserve edits on conflicts and require confirmation before replacing them. Display payment success only after server confirmation. |
| Branding | Compare club colours and activity illustrations on a hero and small cards. | Keep labels outside artwork. Use original or approved open-source assets, locally hosted icons and fonts, and useful fallback content. |
| Accessibility | Try larger text, higher contrast, keyboard shortcuts and recovery. | Keep focus visible, restore focus after dialogs and support equivalent keyboard and pointer actions. Avoid colour-only meaning. |

### Visual values in the mockup

- The default brand is alpine green `#096b60`. Use `--brand` for identity, `--action` for interactive foregrounds and `--wash` for a tinted background. Check each combination when branding changes.
- `--base` is the page background and `--paper` the panel surface. Use `--ink` for primary text, `--sub` for supporting text and `--line` for separators.
- The type sample starts at 14 px for body text and 12 px for supporting labels. Preserve zoom and wrapping. Use a clear page heading followed by meaningful section headings.
- Spacing samples use 4, 8, 12, 16, 24 and 32 px. The default panel radius is 16 px. Share defaults across screens and keep touch targets comfortably sized.
- Keep trip publication, booking state, membership approval and payment state separate. Pair a short label with a visual cue. Give amounts, date ranges and eligibility explanations enough room to wrap.

## Review checklist

1. Check all four widths with a long trip title, a multi-day date range, a guest, a member and an account with limited grants. Repeat with dark colours and larger text.
2. Navigate with Tab and Shift+Tab. Use Enter or Space on actions, arrow keys in person suggestions and Escape on overlays. Check focus returns to the initiating control.
3. Verify accessible names, grouped form controls, visible focus, meaningful status announcements and legibility at 200% zoom. Aim for WCAG 2.2 AA and 44 px touch targets. Include manual screen-reader checks before release.
4. Try unavailable choices, empty lists, an interrupted save and an expired session. Preserve draft edits where safe. Clear private state on account change.
5. Compare the access previews for member, assigned leader, equipment officer, treasurer, administrator and system administrator. In the real application, verify denied server requests and cross-account access separately.
6. Review booking and payment flows with different pricing policies. A pending membership cannot grant a new discount. Show which item blocks checkout and how to continue without losing the other items.

## Source map

- [Preview toolbar](../../client2/mockups/index.html) controls the frame and starting state.
- [Trip Manager mockup](../../client2/mockups/trip-manager.html) contains the shared layout, sample workflows and the `guide()` examples.
- [Reference styles](../../client2/design-system/reference.css) scope example and catalogue styles to the preview.
- [Catalogue controls](../../client2/mockups/review.js) use the [feature register](FEATURES.md) through a generated [local browser copy](../../client2/mockups/feature-register.js). Edit the Markdown source and follow its regeneration instructions.
