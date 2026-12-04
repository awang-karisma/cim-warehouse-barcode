---
name: Warehouse Barcode
description: Utilitarian monochrome workstation for millimeter-accurate barcode printing and Accurate Online warehouse operations.
colors:
  obsidian-primary: "hsl(240 5.9% 10%)"
  obsidian-foreground: "hsl(0 0% 98%)"
  pure-surface: "hsl(0 0% 100%)"
  ink-foreground: "hsl(240 10% 3.9%)"
  muted-zinc: "hsl(240 4.8% 95.9%)"
  muted-slate-text: "hsl(240 3.8% 46.1%)"
  subtle-rule: "hsl(240 5.9% 90%)"
  sidebar-tray: "hsl(0 0% 98%)"
  sidebar-text: "hsl(240 5.3% 26.1%)"
  sidebar-rule: "hsl(220 13% 91%)"
  focus-blue: "hsl(217.2 91.2% 59.8%)"
  status-complete: "#10b981"
  status-processing: "#f59e0b"
  status-pending: "#a855f7"
  status-cancelled: "#ef4444"
  status-incomplete: "#eab308"
typography:
  display:
    fontFamily: "Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 600
    lineHeight: 1.25
    letterSpacing: "-0.025em"
  headline:
    fontFamily: "Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "-0.025em"
  title:
    fontFamily: "Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 600
    lineHeight: 1.35
    letterSpacing: "0em"
  body:
    fontFamily: "Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 400
    lineHeight: 1.5
    letterSpacing: "0em"
  label:
    fontFamily: "Inter, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif"
    fontSize: "0.75rem"
    fontWeight: 500
    lineHeight: 1.35
    letterSpacing: "0em"
  mono-code:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace"
    fontSize: "0.6875rem"
    fontWeight: 600
    lineHeight: 1.2
    letterSpacing: "0em"
rounded:
  sm: "4px"
  md: "6px"
  lg: "8px"
  xl: "12px"
  full: "9999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "16px"
  lg: "24px"
  sheet-pad: "10mm"
components:
  button-primary:
    backgroundColor: "{colors.obsidian-primary}"
    textColor: "{colors.obsidian-foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    padding: "8px 16px"
    height: "40px"
  button-outline:
    backgroundColor: "transparent"
    textColor: "{colors.ink-foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    padding: "8px 16px"
    height: "40px"
  button-destructive:
    backgroundColor: "{colors.status-cancelled}"
    textColor: "{colors.obsidian-foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    padding: "8px 16px"
    height: "40px"
  compact-toolbar-btn:
    backgroundColor: "{colors.pure-surface}"
    textColor: "{colors.ink-foreground}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "0 10px"
    height: "28px"
  input-field:
    backgroundColor: "transparent"
    textColor: "{colors.ink-foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    padding: "8px 12px"
    height: "40px"
  card-container:
    backgroundColor: "{colors.pure-surface}"
    textColor: "{colors.ink-foreground}"
    rounded: "{rounded.lg}"
    padding: "24px"
  metric-chip:
    backgroundColor: "{colors.muted-zinc}"
    textColor: "{colors.muted-slate-text}"
    typography: "{typography.mono-code}"
    rounded: "{rounded.md}"
    padding: "4px 8px"
---

# Design System: Warehouse Barcode

## Overview

**Creative North Star: "The Dispatch Manifest"**

Warehouse Barcode is engineered like a physical dispatch ledger and thermal-print instrument: monochrome, high-contrast, and strictly utilitarian. Every surface stays quiet so dense SKU tables, Accurate Online document states, and millimeter-scaled barcode sheets command immediate visual attention.

The interface avoids consumer SaaS decoration—no gradients, glassmorphism, decorative illustrations, or playful rounded bloat. Instead, crisp 1px borders, tabular monospace readouts, and disciplined semantic status dots turn complex multi-account ERP imports and sticker-sheet calculations into fast, scannable daily workflows on both desktop print stations and mobile floor browsers.

**Key Characteristics:**
- Monochrome zinc ink-on-paper hierarchy where black-and-white barcodes and physical `.print-sheet` previews dominate the viewport.
- Tabular monospace metrics, counters, and SKU codes paired with clean `Inter` operational labels.
- Flat-by-default containers framed by `1px` structural borders, reserving elevation for overlays and physical paper sheets.
- Strict separation between screen workstation chrome (`.no-print`) and physical millimeter (`mm`) print output (`@media print`).

## Colors

A technical-neutral monochrome palette anchored in near-black ink and pure white paper, paired with five high-signal status hues reserved exclusively for operational state and connection telemetry.

### Primary
- **Obsidian Primary** (`hsl(240 5.9% 10%)`): Drives primary action buttons, active tab counters, sidebar brand badges, and high-priority focus states in light mode; flips to near-white (`hsl(0 0% 98%)`) in dark mode for equal contrast.
- **Obsidian Foreground** (`hsl(0 0% 98%)`): High-contrast text and icon fill layered over Obsidian Primary actions and dark status surfaces.

### Neutral
- **Pure Surface** (`hsl(0 0% 100%)`): Primary canvas for the application shell, cards, dialogs, and printable sticker sheets (in dark mode, shifts to `hsl(240 10% 3.9%)`).
- **Ink Foreground** (`hsl(240 10% 3.9%)`): Primary body, heading, and table cell text ensuring crisp legibility against white surfaces.
- **Muted Zinc** (`hsl(240 4.8% 95.9%)`): Secondary button fills, segmented tab trays, metric chip backgrounds, and table hover rows.
- **Muted Slate Text** (`hsl(240 3.8% 46.1%)`): Secondary descriptions, table column headers, metric chip labels, and inactive tab triggers.
- **Subtle Rule** (`hsl(240 5.9% 90%)`): Standard `1px` structural hairline separating cards, form inputs, segmented bars, and table rows.
- **Sidebar Tray** (`hsl(0 0% 98%)`) with **Sidebar Text** (`hsl(240 5.3% 26.1%)`) and **Sidebar Rule** (`hsl(220 13% 91%)`): Slightly recessed navigation rail distinguishing persistent tools from the active workspace.
- **Focus Blue** (`hsl(217.2 91.2% 59.8%)`): Keyboard focus-ring accent within sidebar navigation items.

### Semantic Status
- **Status Complete** (`#10b981`, dark `#34d399`): Completed documents (`selesai`) and live Accurate Online connected indicators.
- **Status Processing** (`#f59e0b`, dark `#fbbf24`): In-progress workflows (`proses`) and disconnected-but-enabled Accurate warnings.
- **Status Pending** (`#a855f7`, dark `#c084fc`): Pending approval or queued document states (`pending`).
- **Status Cancelled / Error** (`#ef4444`, dark `#f87171`): Destructive actions, rejected receipts, and cancelled states (`batal`).
- **Status Incomplete** (`#eab308`, dark `#facc15`): Partially fulfilled or open states (`belum-selesai`).

### Named Rules
**The Monochrome Chrome Rule.** Never introduce decorative brand hues or marketing gradients into workspace chrome; color enters the screen only for semantic status (`complete`, `processing`, `pending`, `cancelled`, `incomplete`) or user-authored label content.

**The Print-Black Invariant.** Inside `@media print`, all backgrounds strip to transparent and all foreground ink forces to pure `#000000` regardless of active screen dark mode.

## Typography

**Display & Body Font:** `Inter` (with `-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif` fallback)
**Label / Mono Font:** `ui-monospace` (with `SFMono-Regular, Menlo, Monaco, Consolas, monospace` fallback)

**Character:** Compact, geometric sans-serif clarity for bilingual (`en` / `id`) labels and actions, paired with tabular monospace (`font-variant-numeric: tabular-nums`) so SKUs, quantities, emails, and millimeter coordinates align vertically across dense rows.

### Hierarchy
- **Display** (`600`, `1.5rem`, `1.25`, `-0.025em`): Top-level page titles (e.g., Warehouse Receiving, User Management).
- **Headline** (`600`, `1.125rem`, `1.2`, `-0.025em`): Card titles and modal headers (`DialogTitle`, `CardTitle`).
- **Title** (`600`, `0.875rem`, `1.35`): Compact summary strips, history sidebar card titles, and navigation brand headers.
- **Body** (`400`, `0.875rem`, `1.5`): Standard descriptions, table cells, form inputs, and alert copy.
- **Label** (`500`, `0.75rem`, `1.35`): Form field labels, compact toolbar buttons (`.df-normal-btn`), badges, and sidebar status text.
- **Mono Code** (`600`, `0.6875rem`, `1.2`, monospace): Metric chips, inline tab counters (`.df-tab-counter`), role tags (`0.625rem` uppercase), and barcode text strings.

### Named Rules
**The Tabular Numerals Rule.** Every dynamic count, quantity stepper, price, millimeter coordinate, and badge counter must render with `font-variant-numeric: tabular-nums` so numbers never jitter as quantities change.

## Layout

The workstation uses a two-zone shell: a collapsible left navigation rail (`256px` / `16rem` expanded, `48px` / `3rem` icon-collapsed, switching to a `288px` / `18rem` slide-out sheet below `768px`) and a full-height `SidebarInset` workspace.

Inside `SidebarInset`, a `64px` (`h-16`) top bar anchors the sidebar trigger, vertical separator, route breadcrumb, language toggle (`EN` / `ID`), theme toggle, and user avatar menu. Below it, `<main>` applies `16px` (`p-4`) padding on mobile and `24px` (`md:p-6`) on desktop with `16px`–`24px` vertical spacing (`gap-4` / `space-y-6`). Complex operational workspaces—such as `/receiving` (`max-w-[1500px]`, `280px` history rail + flexible detail card) and `/barcode` (`Queue` / `Designer` / `Presets` / `Preview` tabs)—organize controls into single-row or responsive-wrap toolbars above full-width data tables or millimeter canvases.

## Elevation & Depth

Surfaces sit flat by default on `1px` structural borders (`hsl(var(--border))`). Depth is communicated through crisp border contrast and subtle neutral tray shifts (`Sidebar Tray`, `Muted Zinc`) rather than heavy drop shadows.

### Shadow Vocabulary
- **Subtle Card Lift** (`box-shadow: 0 1px 2px 0 rgba(0, 0, 0, 0.05)`): Applied lightly to `Card` containers (`shadow-sm`).
- **Active Segment Pill** (`box-shadow: 0 1px 3px 0 rgba(0, 0, 0, 0.1), 0 1px 2px -1px rgba(0, 0, 0, 0.1)`): Lifts the currently selected `TabsTrigger` above its muted tray.
- **Paper Sheet Preview** (`box-shadow: 0 4px 6px -1px rgba(0, 0, 0, 0.1), 0 2px 4px -2px rgba(0, 0, 0, 0.1)`): Applied exclusively to `.print-sheet` previews on screen to simulate physical A4 or thermal paper stock; removed in `@media print`.
- **Modal Overlay** (`box-shadow: 0 10px 15px -3px rgba(0, 0, 0, 0.1), 0 4px 6px -4px rgba(0, 0, 0, 0.1)`): Applied to floating `DialogContent` (`shadow-lg`) over a `bg-background/80` backdrop, plus `backdrop-filter: blur(4px)` on `.df-dock-backdrop` mobile action docks.

### Named Rules
**The Flat-By-Default Rule.** Rest-state cards, tables, and segmented bars rely on `1px` borders; shadows are reserved strictly for active tab pills, floating dialogs/menus, and physical paper previews.

## Shapes

The geometry steps tightly along a `0.5rem` (`8px`) base radius scale:
- **Containers & Alerts (`8px` / `lg`)**: Cards, modal dialogs, alert banners, and segmented tab lists (`rounded-lg`).
- **Interactive Controls (`6px` / `md`)**: Buttons, text inputs, select triggers, active tab pills, table selection rows, and compact `.df-normal-btn` / `.df-metric-chip` controls (`rounded-md`).
- **Micro-Counters (`4px` / `sm`)**: Inline numeric badges (`.df-tab-counter`, `.df-btn-badge`) and close-button focus targets (`rounded-sm`).
- **Avatars & Status Dots (`9999px` / `full`)**: User profile avatars and optional pill badges (`rounded-full`).
- **Physical Print Artifacts (`0px`)**: `.print-sheet`, `.barcode-label`, and `.audit-table` cells stay strictly square (`border-radius: 0`) to match die-cut sticker and receipt geometry.

## Components

Controls are crisp, compact, and decisive—built on Kobalte primitives with `1px` borders, `150ms` color transitions, and clear `2px` focus rings.

### Buttons
- **Shape:** Medium rounded rectangle (`6px` radius).
- **Primary:** Solid `Obsidian Primary` fill with `Obsidian Foreground` text, `40px` height and `16px` horizontal padding (`8px 16px`); `sm` variant drops to `36px` height (`0 12px`) and `12px` text.
- **Hover / Focus:** Primary darkens/softens to `90%` opacity; Outline/Ghost fill with `Muted Zinc`; all variants enforce a `2px` focus-visible ring with `2px` offset.
- **Secondary / Outline / Destructive:** Outline uses `1px` border (`Subtle Rule`) with transparent fill; Destructive uses `Status Cancelled` (`#ef4444`) fill for irreversible delete/discard actions.
- **Compact Toolbar Button (`.df-normal-btn`):** `28px` height (`0 10px` padding), `12px` medium text, `1px` border, with a destructive-tinted hover state for clear actions.

### Chips & Badges
- **Style:** `Badge` uses `6px` radius (`rounded-md`), `2px 10px` padding (`px-2.5 py-0.5`), `12px` semibold text, and `default`, `secondary`, `outline`, `success`, `warning`, or `error` variants.
- **Metric Chip (`.df-metric-chip`):** Compact `4px 8px` pill-box in `Muted Zinc` with `1px` `Subtle Rule` border, displaying muted labels alongside bold `ui-monospace` counts.

### Cards / Containers
- **Corner Style:** `8px` radius (`rounded-lg`).
- **Background:** `Pure Surface` (`hsl(0 0% 100%)` light, `hsl(240 10% 3.9%)` dark).
- **Shadow Strategy:** `shadow-sm` over `1px` `Subtle Rule` border.
- **Internal Padding:** `24px` (`p-6`) standard header/content spacing, tightening to `16px`–`20px` (`p-4 sm:p-5`) in dense workstation summary strips.

### Inputs / Fields
- **Style:** `40px` height (`h-10`), `6px` radius, `1px` `Subtle Rule` border, transparent fill, `8px 12px` padding, `14px` text. Number inputs suppress native browser spin buttons in favor of explicit `±` steppers.
- **Focus & Invalid:** `2px` `Focus Ring` with `2px` offset on focus-visible; `data-[invalid]` switches border and text to error foreground.

### Navigation
- **Sidebar Rail:** Persistent collapsible left rail (`16rem` → `3rem` icon mode) grouping Tools, Integration, and Administration links with `@tabler/icons-solidjs` (`16px` stroke icons) and a footer Accurate Online connection status trigger (`emerald` connected, `amber` disconnected).
- **Workspace Tabs:** `36px` (`h-9`) muted tray (`8px` radius, `4px` padding) containing `6px`-radius triggers; the active tab switches to `Pure Surface` with `shadow`.

### Signature Components: Delivery Flow Segmented Bar & Millimeter Print Sheet
- **Delivery Flow Segmented Bar (`.df-bulk-segmented`):** Horizontal summary and bulk-action strip pairing `.df-metric-chip` tabular readouts on the left with `.df-normal-btn` action triggers and `.df-btn-badge` numeric counters on the right.
- **Millimeter Print Sheet (`.print-sheet`):** Physical `mm`-dimensioned canvas displaying die-cut `.barcode-label` cells (with optional dashed screen guides `.screen-border` and invisible `.skip-placeholder` slots for partially peeled A4 sticker sheets).

## Do's and Don'ts

### Do:
- **Do** preserve `1px` `Subtle Rule` borders as the primary structural separator for cards, tables, and toolbars.
- **Do** use `ui-monospace` with `font-variant-numeric: tabular-nums` for SKUs, prices, quantities, millimeter measurements, and inline counters.
- **Do** use physical millimeter (`mm`) coordinates inside `.print-sheet` and `.barcode-label` previews, and mark screen-only controls with `.no-print`.
- **Do** support both light (`#ffffff`) and dark (`hsl(240 10% 3.9%)`) themes through semantic CSS custom properties (`--background`, `--card`, `--border`, `--muted`).
- **Do** keep button labels, icons (`16px` Tabler stroke icons), and status badges concise so bilingual `EN`/`ID` text never wraps awkwardly inside compact toolbars.

### Don't:
- **Don't** add marketing gradients, glassmorphism blur cards, decorative illustrations, or saturated brand accents to general workspace chrome.
- **Don't** apply drop shadows to `.print-sheet` inside `@media print` or allow dark-mode colors to bleed onto printed labels.
- **Don't** use status hues (`#10b981`, `#f59e0b`, `#a855f7`, `#ef4444`, `#eab308`) for non-status decoration or generic buttons.
- **Don't** re-enable native browser number spinners on quantity inputs where explicit `±` steppers or rapid keyboard entry are used.
