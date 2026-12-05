# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Warehouse & receiving clerks (desktop/laptop):** Prepare and print item and carton barcode labels on A4 sticker sheets or thermal label rolls, import line items from Accurate Online documents, and record inbound goods receipts.
- **Warehouse floor staff (mobile phones/tablets & USB/Bluetooth scanners):** Scan barcodes and handle receiving or stock opname workflows directly on the warehouse floor.
- **Inventory & operations admins:** Configure Accurate Online accounts and active databases, manage reusable page/label layout templates, and administer users, roles, and RBAC permissions.

## Product Purpose

Warehouse Barcode is an internal warehouse barcode printing and Accurate Online operations workstation. It lets warehouse teams turn ERP inventory and transaction lines directly into millimeter-accurate physical barcode labels and execute idempotent receiving workflows without manual SKU re-entry or double-submission risk.

Success means clerks can go from an Accurate Online document or item search to accurately aligned printed stickers in seconds, and floor/receiving updates reconcile deterministically with Accurate Online.

## Positioning

A self-hosted, single-binary internal workstation purpose-built around Indonesian warehouse sticker formats (Tom & Jerry A4 sheets with skip-slot reuse, continuous thermal rolls) and direct Accurate Online integration (`web` SAML/TOTP and `official` HMAC API) with an atomic draft-review-submit state machine for ERP writes.

## Operating Context

- **Deployment:** Internal company workstation deployed as a self-hosted Go single binary (`embed_frontend`) or Docker container backed by SQLite (or Postgres), with optional Google OAuth (or auth-bypass mode in trusted local environments).
- **Printing workflows:** Browser `window.print()` with `@media print` millimeter geometry across A4 sticker grids (including `skipCount` 0–50 for partially used sheets) and continuous thermal rolls, plus a drag-and-drop millimeter label layout designer.
- **ERP workflows:** Multi-account Accurate Online connections (`web` provider with SAML SSO + TOTP MFA; `official` HMAC-SHA256 provider) feeding item lookup, 6 read-only document sources (`receive-item`, `purchase-order`, `sales-order`, `delivery-order`, `stock-opname-order`, `stock-opname-result`), and `/receiving` safe-write submission.
- **Devices & input:** Desktop/laptop browsers at print stations alongside mobile/tablet browsers and HID/camera barcode scanning on the warehouse floor.

## Capabilities and Constraints

- **Label engine:** 5 barcode symbologies (`CODE128`, `CODE39`, `EAN-13`, `QR`, `Data Matrix`), 9 element types (`company`, `itemName`, `barcode`, `barcodeText`, `itemCode`, `price`, `unit`, `line`, `customText`), built-in presets (`tj-108`, `tj-121`, `thermal-50-30`, `thermal-40-20`, etc.), and persisted custom page designs / layout presets.
- **Safe-write & ERP constraints:** Accurate Online writes must preserve the local `draft` → `reviewed` → `submitting` → `submitted` / `submit_failed` / `submit_unknown` state machine, atomic claim locking, `uniqueDataNumber` idempotency, and explicit `account_id` + `database_id` binding.
- **Security & RBAC constraints:** Preserve granular permission enforcement (`design`, `preset`, `accurate`, `accurate_account`, `receiving`, `user`, `role`, `system`) across backend handlers and frontend `<PermissionGuard>` / navigation gating, plus AES-256-GCM encryption and secret redaction for stored Accurate credentials.
- **Localization:** Bilingual English (`en`) and Indonesian (`id`) UI via `@solid-primitives/i18n` (`web/src/i18n/`).
- **Frontend status ownership:** Pages read reactive Accurate status from `activeStatus()` (`web/src/stores/accurateAuth.ts`) rather than fetching `/api/v1/accurate/status` independently.
- **Platform boundaries:** Pure-Go backend (`CGO_ENABLED=0`), SolidJS + Vite + Tailwind CSS v4 frontend. Direct raw ESC/POS or ZPL thermal printer streaming, camera/HID scanner components, and outbound picking / stock opname write flows are documented roadmap/planning initiatives, not shipped capabilities.

## Brand Commitments

- **Product name:** `Warehouse Barcode` (preserved across page title, navigation, and workspace copy).
- **Legal/policy routes:** Existing `/privacy` and `/terms` pages remain part of the app shell.

## Evidence on Hand

- **Working application:** Full Go backend (`cmd/barcode-server`, `pkg/`) and SolidJS SPA (`web/src/`) with built-in paper/thermal presets (`web/src/stores/barcodeConfig.ts`), 6 Accurate document workspaces, `/receiving`, `/accurate`, `/admin/users`, `/admin/roles`, and `/admin/rbac-template`.
- **Architecture & protocol docs:** `docs/architecture.md`, `docs/barcode-printing.md`, `docs/accurate-integration.md`, `docs/accurate-web-write-protocol.md`, `docs/security-rbac.md`, `docs/api-reference.md`, and `docs/plan/warehouse-scan-improvement-index.md`.
- **Absences not to fabricate:** No external customer testimonials, third-party SaaS pricing, public marketing benchmarks, or custom brand logo image files exist in the repository.

## Product Principles

1. **Physical accuracy over screen approximation:** Label coordinates, print previews, and sticker presets stay strictly anchored in millimeters so printed labels match physical media.
2. **Idempotent, explicit ERP state:** Never hide Accurate Online account/database binding or retry ambiguous ERP writes without deterministic claim and reconciliation guards.
3. **Speed at the desk and on the floor:** Keep queue entry, document import, skip-slot printing, and scan/receiving actions fast and scannable on both desktop workstations and mobile devices.
4. **Role-scoped clarity:** Surface only the accounts, mutations, and admin controls permitted by the operator's RBAC capabilities.
