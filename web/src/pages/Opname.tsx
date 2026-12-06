import { type Component, createEffect, createMemo, createResource, createSignal, For, onCleanup, Show } from 'solid-js';
import { PermissionGuard, useAuth } from '~/auth';
import * as api from '~/api';
import { useI18n } from '~/i18n';
import type {
  OpnameAccount,
  OpnameAccurateSerial,
  OpnameAutoNumber,
  OpnameItemCandidate,
  OpnameLine,
  OpnameLineSerial,
  OpnameOrderSummary,
  OpnameScanEvent,
  OpnameSession,
  OpnameWarehouse,
  OpnameWarehouseScope,
} from '~/types';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';
import { Badge } from '~/components/ui/badge';
import { Button } from '~/components/ui/button';
import {
  IconAlertTriangle,
  IconBarcode,
  IconCheck,
  IconClipboardCheck,
  IconDownload,
  IconEye,
  IconEyeOff,
  IconHistory,
  IconLink,
  IconLock,
  IconLockOpen,
  IconMinus,
  IconPlus,
  IconRefresh,
  IconSearch,
  IconSend,
  IconVolume,
  IconVolumeOff,
  IconX,
} from '@tabler/icons-solidjs';
const errMsg = (e: unknown) => (e instanceof Error ? e.message : 'Request failed');

type FilterTab = 'all' | 'counted' | 'uncounted' | 'shortage' | 'overage' | 'matched';

function playScanTone(kind: 'ok' | 'new' | 'ambiguous' | 'err', muted: boolean) {
  if (muted || typeof window === 'undefined') return;
  try {
    if (typeof AudioContext === 'undefined') return;
    const ctx = new AudioContext();
    const beep = (freq: number, start: number, dur: number, type: OscillatorType = 'sine') => {
      const osc = ctx.createOscillator();
      const gain = ctx.createGain();
      osc.type = type;
      osc.frequency.setValueAtTime(freq, ctx.currentTime + start);
      gain.gain.setValueAtTime(0.08, ctx.currentTime + start);
      gain.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + start + dur);
      osc.connect(gain);
      gain.connect(ctx.destination);
      osc.start(ctx.currentTime + start);
      osc.stop(ctx.currentTime + start + dur);
    };
    if (kind === 'ok') {
      beep(920, 0, 0.08);
    } else if (kind === 'new') {
      beep(780, 0, 0.07);
      beep(1040, 0.08, 0.09);
    } else if (kind === 'ambiguous') {
      beep(520, 0, 0.11, 'triangle');
    } else {
      beep(240, 0, 0.18, 'sawtooth');
    }
    setTimeout(() => void ctx.close(), 350);
  } catch {
    // ignore audio restrictions
  }
}

function fmtQty(v: number | null | undefined): string {
  if (v === null || v === undefined) return '—';
  return Number.isInteger(v) ? String(v) : v.toFixed(2).replace(/\.?0+$/, '');
}

export const Opname: Component = () => {
  const { t } = useI18n();
  return <PermissionGuard
    permission="opname:read"
    fallback={<Alert variant="destructive" class="m-6"><AlertTitle>{t('opname.accessDeniedTitle')}</AlertTitle><AlertDescription>{t('opname.accessDeniedDesc')}</AlertDescription></Alert>}
  ><OpnameWorkspace /></PermissionGuard>;
};

const OpnameWorkspace: Component = () => {
  const auth = useAuth();
  const { t } = useI18n();

  const canWrite = () => auth.hasPermission('opname:write');
  const canReview = () => auth.hasPermission('opname:review');
  const canExport = () => auth.hasPermission('opname:export');
  const canSubmit = () => auth.hasPermission('opname:submit');
  const canManageWarehouseScopes = () => auth.hasPermission('accurate_account:update');
  const [accounts, { refetch: refetchAccounts }] = createResource(api.listOpnameAccounts);
  const [sessions, { refetch: refetchSessions }] = createResource(() => api.listOpnameSessions(1));

  const [activeSession, setActiveSession] = createSignal<OpnameSession | undefined>();
  const [creatingNew, setCreatingNew] = createSignal(false);
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal('');
  const [scanBanner, setScanBanner] = createSignal<{ tone: 'ok' | 'warn' | 'err'; text: string } | null>(null);

  // New session setup state
  const [selectedAccountKey, setSelectedAccountKey] = createSignal('');
  const [startMode, setStartMode] = createSignal<'order' | 'warehouse'>('order');
  const [orders, setOrders] = createSignal<OpnameOrderSummary[]>([]);
  const [selectedOrderId, setSelectedOrderId] = createSignal<number>(0);
  const [warehouses, setWarehouses] = createSignal<OpnameWarehouse[]>([]);
  const [warehousesRestricted, setWarehousesRestricted] = createSignal(false);
  const [selectedWarehouseId, setSelectedWarehouseId] = createSignal<number>(0);
  const [newBlindMode, setNewBlindMode] = createSignal(true);
  const [newNotes, setNewNotes] = createSignal('');

  // Warehouse scope admin editor state
  const [editingScopes, setEditingScopes] = createSignal(false);
  const [allAccountWarehouses, setAllAccountWarehouses] = createSignal<OpnameWarehouse[]>([]);
  const [scopeCheckedIds, setScopeCheckedIds] = createSignal<number[]>([]);

  // Scanner & autocomplete state
  let scanInputEl: HTMLInputElement | undefined;
  const [scanCode, setScanCode] = createSignal('');
  const [candidates, setCandidates] = createSignal<OpnameItemCandidate[]>([]);
  const [popupOpen, setPopupOpen] = createSignal(false);
  const [highlightIdx, setHighlightIdx] = createSignal(-1);
  const [scanBusy, setScanBusy] = createSignal(false);
  const [soundMuted, setSoundMuted] = createSignal(false);
  let debounceTimer: ReturnType<typeof setTimeout> | undefined;

  // Table filter & pagination state
  const [filterTab, setFilterTab] = createSignal<FilterTab>('all');
  const [tableSearch, setTableSearch] = createSignal('');
  const [tablePage, setTablePage] = createSignal(1);
  const PAGE_SIZE = 100;

  // Opt-in SN/Batch inline drawer state (keyed by line.id)
  const [openSerialLineId, setOpenSerialLineId] = createSignal<number | null>(null);
  const [serialDrafts, setSerialDrafts] = createSignal<OpnameLineSerial[]>([]);
  const [serialSyncCount, setSerialSyncCount] = createSignal(true);
  const [newSerialCode, setNewSerialCode] = createSignal('');
  const [newSerialQty, setNewSerialQty] = createSignal(1);
  const [newSerialExp, setNewSerialExp] = createSignal('');
  const [accurateSerialHints, setAccurateSerialHints] = createSignal<OpnameAccurateSerial[]>([]);
  const [serialErr, setSerialErr] = createSignal('');

  // Export preview warning state
  const [exportWarnings, setExportWarnings] = createSignal<{ mode: 'full' | 'incremental'; rowCount: number; warnings: string[] } | null>(null);

  // Direct Submit, Numbering, Order Binding & Scan Events
  const [numberingOptions, setNumberingOptions] = createSignal<OpnameAutoNumber[]>([]);
  const [selectedNumberingId, setSelectedNumberingId] = createSignal<number>(0);
  const [submitWarningMsgs, setSubmitWarningMsgs] = createSignal<string[]>([]);
  const [bindOrderOpen, setBindOrderOpen] = createSignal(false);
  const [bindOrders, setBindOrders] = createSignal<OpnameOrderSummary[]>([]);
  const [bindOrderId, setBindOrderId] = createSignal<number>(0);
  const [eventsOpen, setEventsOpen] = createSignal(false);
  const [scanEvents, setScanEvents] = createSignal<OpnameScanEvent[]>([]);
  onCleanup(() => {
    clearTimeout(debounceTimer);
  });

  const selectedAccount = createMemo<OpnameAccount | undefined>(() => {
    const key = selectedAccountKey();
    if (!key) return undefined;
    const [aid, did] = key.split(':').map(Number);
    return accounts()?.items.find((a) => a.id === aid && a.database_id === did);
  });

  createEffect(() => {
    const list = accounts()?.items;
    if (!selectedAccountKey() && list?.length) {
      const first = list.find((a) => a.connected) ?? list[0];
      if (first) setSelectedAccountKey(`${first.id}:${first.database_id}`);
    }
  });

  const loadLookupsForAccount = async (acc: OpnameAccount) => {
    if (!acc.connected) {
      setOrders([]);
      setWarehouses([]);
      return;
    }
    try {
      const [ordRes, whRes] = await Promise.all([
        api.listOpnameOrders(acc.id, acc.database_id),
        api.listOpnameWarehouses(acc.id, acc.database_id),
      ]);
      setOrders(ordRes.items);
      if (ordRes.items.length > 0) setSelectedOrderId(ordRes.items[0].id);
      else setSelectedOrderId(0);
      setWarehouses(whRes.items);
      setWarehousesRestricted(whRes.restricted);
      if (whRes.items.length > 0) setSelectedWarehouseId(whRes.items[0].id);
      else setSelectedWarehouseId(0);
    } catch (e) {
      setError(errMsg(e));
    }
  };

  createEffect(() => {
    const acc = selectedAccount();
    if (acc && (creatingNew() || !activeSession())) {
      void loadLookupsForAccount(acc);
    }
  });

  const openSession = async (id: number) => {
    setError('');
    setExportWarnings(null);
    setSubmitWarningMsgs([]);
    setOpenSerialLineId(null);
    setBindOrderOpen(false);
    setEventsOpen(false);
    setBusy(true);
    try {
      const sess = await api.getOpnameSession(id);
      setActiveSession(sess);
      setScanEvents(sess.scan_events ?? []);
      setSelectedNumberingId(sess.type_auto_number || 0);
      setCreatingNew(false);
      setTablePage(1);
      void loadNumberingForSession(sess);
      setTimeout(() => scanInputEl?.focus(), 50);
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const loadNumberingForSession = async (sess: OpnameSession) => {
    try {
      const res = await api.listOpnameNumbering(sess.account_id, sess.database_id);
      setNumberingOptions(res.items);
      if (!sess.type_auto_number && res.items.length > 0) {
        setSelectedNumberingId(res.items[0].id);
      }
    } catch {
      setNumberingOptions([]);
    }
  };

  const handleCreateSession = async () => {
    const acc = selectedAccount();
    if (!acc || !acc.connected) {
      setError(t('opname.errors.connectAccount'));
      return;
    }
    if (startMode() === 'order' && selectedOrderId() <= 0) {
      setError(t('opname.errors.selectOrder'));
      return;
    }
    if (startMode() === 'warehouse' && selectedWarehouseId() <= 0) {
      setError(t('opname.errors.selectWarehouse'));
      return;
    }
    setError('');
    setBusy(true);
    try {
      const wh = warehouses().find((w) => w.id === selectedWarehouseId());
      const sess = await api.createOpnameSession({
        account_id: acc.id,
        database_id: acc.database_id,
        opname_order_id: startMode() === 'order' ? selectedOrderId() : 0,
        warehouse_id: startMode() === 'warehouse' ? selectedWarehouseId() : 0,
        warehouse_name: startMode() === 'warehouse' ? wh?.name ?? '' : '',
        blind_mode: canReview() ? newBlindMode() : true,
        notes: newNotes(),
      });
      setActiveSession(sess);
      setScanEvents(sess.scan_events ?? []);
      setSelectedNumberingId(sess.type_auto_number || 0);
      setSubmitWarningMsgs([]);
      setCreatingNew(false);
      setTablePage(1);
      void loadNumberingForSession(sess);
      void refetchSessions();
      setTimeout(() => scanInputEl?.focus(), 50);
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const openWarehouseScopeEditor = async () => {
    const acc = selectedAccount();
    if (!acc) return;
    setError('');
    try {
      // Load existing scopes + fetch unfiltered warehouses by temporarily reading scopes and accurate warehouses
      const [whRes, scopeRes] = await Promise.all([
        api.listOpnameWarehouses(acc.id, acc.database_id),
        api.getOpnameWarehouseScopes(acc.id, acc.database_id),
      ]);
      // Note: if restricted, listOpnameWarehouses already filtered; combine with existing scopes so nothing is lost
      const map = new Map<number, OpnameWarehouse>();
      for (const w of whRes.items) map.set(w.id, w);
      for (const sc of scopeRes.items) {
        if (!map.has(sc.warehouse_id)) {
          map.set(sc.warehouse_id, { id: sc.warehouse_id, name: sc.warehouse_name, defaultWarehouse: false, scrapWarehouse: false, suspended: false });
        }
      }
      setAllAccountWarehouses(Array.from(map.values()));
      setScopeCheckedIds(scopeRes.items.map((s) => s.warehouse_id));
      setEditingScopes(true);
    } catch (e) {
      setError(errMsg(e));
    }
  };

  const saveWarehouseScopes = async () => {
    const acc = selectedAccount();
    if (!acc) return;
    setBusy(true);
    try {
      const checked = new Set(scopeCheckedIds());
      const scopes: OpnameWarehouseScope[] = allAccountWarehouses()
        .filter((w) => checked.has(w.id))
        .map((w) => ({
          account_id: acc.id,
          database_id: acc.database_id,
          warehouse_id: w.id,
          warehouse_name: w.name,
        }));
      await api.setOpnameWarehouseScopes(acc.id, acc.database_id, scopes);
      setEditingScopes(false);
      await loadLookupsForAccount(acc);
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const editable = () => {
    const s = activeSession();
    const sub = s?.submit_status ?? 'draft';
    return Boolean(s && s.status === 'active' && (sub === 'draft' || sub === 'submit_failed') && s.is_lock_owner && canWrite());
  };

  const submitBadge = (sess: OpnameSession) => {
    switch (sess.submit_status) {
      case 'reviewed':
        return { label: t('opname.submitFlow.statusReviewed'), variant: 'secondary' as const };
      case 'submitting':
        return { label: t('opname.submitFlow.statusSubmitting'), variant: 'outline' as const };
      case 'submitted':
        return { label: `${t('opname.submitFlow.statusSubmitted')}${sess.accurate_result_number ? ` · ${sess.accurate_result_number}` : ''}`, variant: 'default' as const };
      case 'submit_unknown':
        return { label: t('opname.submitFlow.statusUnknown'), variant: 'error' as const };
      case 'submit_failed':
        return { label: t('opname.submitFlow.statusFailed'), variant: 'error' as const };
      default:
        return { label: t('opname.submitFlow.statusDraft'), variant: 'outline' as const };
    }
  };
  const applyLineUpdate = (updated: OpnameLine) => {
    setActiveSession((prev) => {
      if (!prev) return prev;
      const lines = [...(prev.lines ?? [])];
      const idx = lines.findIndex((l) => l.id === updated.id);
      if (idx >= 0) {
        lines[idx] = updated;
      } else {
        lines.push(updated);
      }
      // Recompute multi-unit variance if book_qty is visible
      if (prev.can_view_book_stock) {
        const totalBase = new Map<number, number>();
        for (const l of lines) {
          totalBase.set(l.accurate_item_id, (totalBase.get(l.accurate_item_id) ?? 0) + l.counted_qty * l.unit_ratio);
        }
        for (let i = 0; i < lines.length; i++) {
          const b = lines[i].book_qty;
          if (b !== null && b !== undefined) {
            lines[i] = { ...lines[i], variance: (totalBase.get(lines[i].accurate_item_id) ?? 0) - b };
          }
        }
      }
      return { ...prev, lines };
    });
  };

  const handleTakeOver = async () => {
    const s = activeSession();
    if (!s) return;
    setBusy(true);
    setError('');
    try {
      const next = await api.takeOverOpnameLock(s.id);
      setActiveSession(next);
      void refetchSessions();
      setTimeout(() => scanInputEl?.focus(), 50);
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleToggleBlindMode = async () => {
    const s = activeSession();
    if (!s || !canReview()) return;
    setBusy(true);
    setError('');
    try {
      const next = await api.setOpnameBlindMode(s.id, !s.blind_mode);
      setActiveSession(next);
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleRefreshStock = async (accurateItemId = 0) => {
    const s = activeSession();
    if (!s || !canReview()) return;
    setBusy(true);
    setError('');
    try {
      const next = await api.refreshOpnameStock(s.id, accurateItemId);
      setActiveSession(next);
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleToggleComplete = async () => {
    const s = activeSession();
    if (!s) return;
    setBusy(true);
    setError('');
    try {
      const next = await api.completeOpnameSession(s.id, s.status === 'active');
      setActiveSession(next);
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleOpenBindOrder = async () => {
    const s = activeSession();
    if (!s) return;
    setError('');
    try {
      const res = await api.listOpnameOrders(s.account_id, s.database_id);
      setBindOrders(res.items);
      setBindOrderId(res.items[0]?.id ?? 0);
      setBindOrderOpen(true);
    } catch (e) {
      setError(errMsg(e));
    }
  };

  const handleBindOrder = async () => {
    const s = activeSession();
    if (!s || bindOrderId() <= 0) return;
    setBusy(true);
    setError('');
    try {
      const next = await api.bindOpnameOrder(s.id, bindOrderId());
      setActiveSession(next);
      setBindOrderOpen(false);
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleReviewSession = async () => {
    const s = activeSession();
    if (!s || !canReview()) return;
    const numId = selectedNumberingId() || s.type_auto_number;
    if (!numId) {
      setError(t('opname.errors.selectNumbering'));
      return;
    }
    setBusy(true);
    setError('');
    setSubmitWarningMsgs([]);
    try {
      const next = await api.reviewOpnameSession(s.id, {
        revision: s.revision,
        type_auto_number: numId,
      });
      setActiveSession(next);
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleReopenToDraft = async () => {
    const s = activeSession();
    if (!s || !canReview()) return;
    setBusy(true);
    setError('');
    setSubmitWarningMsgs([]);
    try {
      const next = await api.reopenOpnameSession(s.id, s.revision);
      setActiveSession(next);
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleSubmitSession = async (ignoreWarning = false) => {
    const s = activeSession();
    if (!s || !canSubmit()) return;
    setBusy(true);
    setError('');
    try {
      const res = await api.submitOpnameSession(s.id, {
        revision: s.revision,
        type_auto_number: selectedNumberingId() || s.type_auto_number,
        ignore_warning: ignoreWarning,
      });
      setActiveSession(res.session);
      if (res.has_warnings && res.messages?.length) {
        setSubmitWarningMsgs(res.messages);
      } else {
        setSubmitWarningMsgs([]);
      }
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleReconcileSession = async () => {
    const s = activeSession();
    if (!s || !canSubmit()) return;
    setBusy(true);
    setError('');
    try {
      const next = await api.reconcileOpnameSession(s.id, s.revision);
      setActiveSession(next);
      void refetchSessions();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const handleToggleEvents = async () => {
    const s = activeSession();
    if (!s) return;
    const next = !eventsOpen();
    setEventsOpen(next);
    if (next) {
      try {
        const res = await api.listOpnameScanEvents(s.id, 100);
        setScanEvents(res.items);
      } catch {
        // keep existing events
      }
    }
  };

  // Autocomplete search while typing (does NOT auto-add before Enter)
  const triggerAutocomplete = (query: string) => {
    clearTimeout(debounceTimer);
    const q = query.trim();
    const s = activeSession();
    if (!q || !s) {
      setCandidates([]);
      setPopupOpen(false);
      setHighlightIdx(-1);
      return;
    }
    debounceTimer = setTimeout(async () => {
      // First surface instant local matches from session lines
      const ql = q.toLowerCase();
      const localSeen = new Set<number>();
      const localHits: OpnameItemCandidate[] = [];
      for (const l of s.lines ?? []) {
        if (localSeen.has(l.accurate_item_id)) continue;
        if (
          l.item_no.toLowerCase().includes(ql) ||
          l.item_name.toLowerCase().includes(ql) ||
          (l.upc_no && l.upc_no.toLowerCase().includes(ql))
        ) {
          localSeen.add(l.accurate_item_id);
          localHits.push({
            id: l.accurate_item_id,
            no: l.item_no,
            name: l.item_name,
            upcNo: l.upc_no,
            units: l.available_units,
            manageSN: l.manage_sn,
            forceSN: l.force_sn,
            manageExpired: l.manage_expired,
            serialNumberType: l.serial_number_type,
          });
        }
        if (localHits.length >= 10) break;
      }
      if (localHits.length > 0) {
        setCandidates(localHits.slice(0, 15));
        setPopupOpen(true);
        setHighlightIdx(0);
        return;
      }

      try {
        const res = await api.searchOpnameItems(s.account_id, s.database_id, q, 1);
        if (scanCode().trim() !== q) return;
        const merged = [...localHits];
        for (const item of res.items) {
          if (!localSeen.has(item.id)) {
            localSeen.add(item.id);
            merged.push(item);
          }
        }
        setCandidates(merged.slice(0, 15));
        setPopupOpen(merged.length > 0);
        setHighlightIdx(merged.length > 0 ? 0 : -1);
      } catch {
        // Keep local hits if Accurate lookup fails momentarily
      }
    }, 180);
  };

  const [pendingScans, setPendingScans] = createSignal(0);
  const scanQueue: Array<{ code?: string; accurate_item_id?: number; optimisticLineId?: number }> = [];
  let drainingQueue = false;

  const drainScanQueue = async () => {
    if (drainingQueue) return;
    drainingQueue = true;
    setScanBusy(true);
    try {
      while (scanQueue.length > 0) {
        const item = scanQueue.shift()!;
        const s = activeSession();
        if (!s) break;
        try {
          const res = await api.scanOpnameItem(s.id, {
            code: item.code,
            accurate_item_id: item.accurate_item_id,
            delta_qty: 1,
          });
          if (res.match_type === 'matched' && res.line) {
            applyLineUpdate(res.line);
            if (eventsOpen()) {
			void api.listOpnameScanEvents(s.id).then(setScanEvents).catch(() => {});
            }
            if (!item.optimisticLineId) {
              playScanTone('new', soundMuted());
            }
            setScanBanner({
              tone: 'ok',
              text: `${res.line.item_no} — ${res.line.item_name} (+1 ${res.line.unit_name} → ${fmtQty(res.line.counted_qty)} ${res.line.unit_name})`,
            });
          } else if (res.match_type === 'ambiguous') {
            setCandidates(res.candidates);
            setPopupOpen(true);
            setHighlightIdx(res.candidates.length > 0 ? 0 : -1);
            playScanTone('ambiguous', soundMuted());
            setScanBanner({
              tone: 'warn',
              text: t('opname.scan.ambiguousHint'),
            });
          } else {
            setCandidates([]);
            setPopupOpen(false);
            setHighlightIdx(-1);
            playScanTone('err', soundMuted());
            setScanBanner({
              tone: 'err',
              text: `${t('opname.scan.notFound')}: "${item.code ?? ''}"`,
            });
          }
        } catch (e) {
          playScanTone('err', soundMuted());
          setError(errMsg(e));
        } finally {
          setPendingScans((n) => Math.max(0, n - 1));
        }
      }
    } finally {
      drainingQueue = false;
      setScanBusy(false);
    }
  };

  const commitScan = async (payload: { code?: string; accurate_item_id?: number }) => {
    const s = activeSession();
    if (!s || !editable()) return;
    clearTimeout(debounceTimer);
    setError('');
    setScanCode('');
    setPopupOpen(false);
    setHighlightIdx(-1);

    const q = (payload.code ?? '').trim().toLowerCase();
    const matchedLine = payload.accurate_item_id
      ? (s.lines ?? []).find((l) => l.accurate_item_id === payload.accurate_item_id)
      : (s.lines ?? []).find(
          (l) => l.item_no.toLowerCase() === q || (l.upc_no && l.upc_no.toLowerCase() === q),
        );

    if (matchedLine) {
      const nextQty = matchedLine.counted_qty + 1;
      applyLineUpdate({ ...matchedLine, counted_qty: nextQty });
      playScanTone('ok', soundMuted());
      setScanBanner({
        tone: 'ok',
        text: `${matchedLine.item_no} — ${matchedLine.item_name} (+1 ${matchedLine.unit_name} → ${fmtQty(nextQty)} ${matchedLine.unit_name})`,
      });
    }

    scanQueue.push({ ...payload, optimisticLineId: matchedLine?.id });
    setPendingScans((n) => n + 1);
    scanInputEl?.focus();
    void drainScanQueue();
  };

  const handleScanKeyDown = (e: KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      if (candidates().length > 0) {
        e.preventDefault();
        setPopupOpen(true);
        setHighlightIdx((i) => (i + 1) % candidates().length);
      }
      return;
    }
    if (e.key === 'ArrowUp') {
      if (candidates().length > 0) {
        e.preventDefault();
        setPopupOpen(true);
        setHighlightIdx((i) => (i <= 0 ? candidates().length - 1 : i - 1));
      }
      return;
    }
    if (e.key === 'Escape') {
      setPopupOpen(false);
      setHighlightIdx(-1);
      return;
    }
    if (e.key === 'Enter') {
      e.preventDefault();
      const idx = highlightIdx();
      const list = candidates();
      if (popupOpen() && idx >= 0 && idx < list.length) {
        void commitScan({ accurate_item_id: list[idx].id });
        return;
      }
      const code = scanCode().trim();
      if (code) {
        void commitScan({ code });
      }
    }
  };

  const patchLine = async (line: OpnameLine, patch: { counted_qty?: number; unit_id?: number; unit_name?: string; unit_ratio?: number; notes?: string }) => {
    const s = activeSession();
    if (!s || !editable()) return;
    setError('');
    try {
      const updated = await api.updateOpnameLine(s.id, line.id, patch);
      applyLineUpdate(updated);
    } catch (e) {
      setError(errMsg(e));
    }
  };

  const openSerialDrawer = async (line: OpnameLine) => {
    if (openSerialLineId() === line.id) {
      setOpenSerialLineId(null);
      return;
    }
    setOpenSerialLineId(line.id);
    setSerialDrafts(line.serials.map((s) => ({ ...s })));
    setSerialSyncCount(true);
    setNewSerialCode('');
    setNewSerialQty(1);
    setNewSerialExp('');
    setSerialErr('');
    setAccurateSerialHints([]);
    const sess = activeSession();
    if (sess) {
      try {
        const res = await api.getOpnameLineAccurateSerials(sess.id, line.id);
        setAccurateSerialHints(res.items);
      } catch {
        // optional helper; ignore errors
      }
    }
  };

  const addSerialDraft = (line: OpnameLine) => {
    const code = newSerialCode().trim();
    if (!code) return;
    const isBatch = line.serial_number_type === 'BATCH';
    const existingIdx = serialDrafts().findIndex((d) => d.serial_number.toLowerCase() === code.toLowerCase());
    if (existingIdx >= 0) {
      if (!isBatch) {
        playScanTone('err', soundMuted());
        setSerialErr(`Duplicate serial number: ${code}`);
        return;
      }
      setSerialDrafts((prev) =>
        prev.map((d, i) => (i === existingIdx ? { ...d, quantity: d.quantity + (newSerialQty() || 1) } : d))
      );
    } else {
      setSerialDrafts((prev) => [
        ...prev,
        {
          serial_number: code,
          quantity: isBatch ? Math.max(1, newSerialQty() || 1) : 1,
          expired_date: newSerialExp().trim(),
        },
      ]);
    }
    setSerialErr('');
    setNewSerialCode('');
    setNewSerialQty(1);
    playScanTone('ok', soundMuted());
  };

  const saveSerialDrawer = async (line: OpnameLine) => {
    const s = activeSession();
    if (!s || !editable()) return;
    setBusy(true);
    setSerialErr('');
    try {
      const updated = await api.setOpnameLineSerials(s.id, line.id, serialDrafts(), serialSyncCount());
      applyLineUpdate(updated);
      setOpenSerialLineId(null);
      setTimeout(() => scanInputEl?.focus(), 40);
    } catch (e) {
      setSerialErr(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  const triggerExport = async (mode: 'full' | 'incremental') => {
    const s = activeSession();
    if (!s || !canExport()) return;
    setError('');
    try {
      const preview = await api.previewOpnameExport(s.id, mode);
      if (preview.row_count === 0) {
        setError(mode === 'incremental' ? t('opname.export.emptyIncremental') : t('opname.export.emptyFull'));
        return;
      }
      if (preview.warnings && preview.warnings.length > 0) {
        setExportWarnings({ mode, rowCount: preview.row_count, warnings: preview.warnings });
        return;
      }
      await downloadExport(s.id, mode);
    } catch (e) {
      setError(errMsg(e));
    }
  };

  const downloadExport = async (sessionId: number, mode: 'full' | 'incremental') => {
    setExportWarnings(null);
    const a = document.createElement('a');
    a.href = api.getOpnameExportDownloadUrl(sessionId, mode);
    a.download = '';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => void openSession(sessionId), 500);
  };

  const filteredLines = createMemo(() => {
    const s = activeSession();
    if (!s?.lines) return [];
    const tab = filterTab();
    const q = tableSearch().trim().toLowerCase();
    return s.lines.filter((l) => {
      if (q && !l.item_no.toLowerCase().includes(q) && !l.item_name.toLowerCase().includes(q) && !l.notes.toLowerCase().includes(q)) {
        return false;
      }
      if (tab === 'counted') return l.counted_qty > 0;
      if (tab === 'uncounted') return l.counted_qty === 0;
      if (s.can_view_book_stock && l.variance !== null) {
        if (tab === 'shortage') return l.variance < 0;
        if (tab === 'overage') return l.variance > 0;
        if (tab === 'matched') return l.variance === 0;
      }
      return true;
    });
  });

  const pagedLines = createMemo(() => {
    const all = filteredLines();
    const start = (tablePage() - 1) * PAGE_SIZE;
    return all.slice(start, start + PAGE_SIZE);
  });

  const totalPages = createMemo(() => Math.max(1, Math.ceil(filteredLines().length / PAGE_SIZE)));

  const summaryCounts = createMemo(() => {
    const lines = activeSession()?.lines ?? [];
    let counted = 0;
    let shortage = 0;
    let overage = 0;
    for (const l of lines) {
      if (l.counted_qty > 0) counted++;
      if (l.variance !== null) {
        if (l.variance < 0) shortage++;
        else if (l.variance > 0) overage++;
      }
    }
    return { total: lines.length, counted, uncounted: lines.length - counted, shortage, overage };
  });

  return (
      <main class="mx-auto max-w-[1540px] space-y-4 p-4 md:p-6">
        {/* Header Bar */}
        <header class="flex flex-wrap items-center justify-between gap-3 border-b pb-4">
          <div>
            <h1 class="text-2xl font-semibold tracking-tight">{t('opname.title')}</h1>
            <p class="text-sm text-muted-foreground">{t('opname.subtitle')}</p>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              onClick={() => setSoundMuted((m) => !m)}
              title={soundMuted() ? t('opname.soundOff') : t('opname.soundOn')}
            >
              <Show when={soundMuted()} fallback={<IconVolume class="mr-1.5 size-4" />}>
                <IconVolumeOff class="mr-1.5 size-4" />
              </Show>
              {soundMuted() ? t('opname.soundOff') : t('opname.soundOn')}
            </Button>
            <Show when={canWrite()}>
              <Button
                size="sm"
                onClick={() => {
                  setCreatingNew(true);
                  setError('');
                  setExportWarnings(null);
                  void refetchAccounts();
                }}
              >
                <IconPlus class="mr-1.5 size-4" />
                {t('opname.newSession')}
              </Button>
            </Show>
          </div>
        </header>

        <Show when={error()}>
          <Alert variant="destructive">
            <IconAlertTriangle class="size-4" />
            <AlertTitle>{t('common.error')}</AlertTitle>
            <AlertDescription>{error()}</AlertDescription>
          </Alert>
        </Show>

        <div class="grid gap-5 lg:grid-cols-[290px_minmax(0,1fr)]">
          {/* Left Rail: Session List */}
          <aside class="h-fit rounded-lg border bg-card">
            <div class="flex items-center justify-between border-b px-4 py-3">
              <span class="text-sm font-semibold">{t('opname.sessionsHeading')}</span>
              <Button variant="ghost" size="sm" class="h-7 px-2" onClick={() => void refetchSessions()}>
                <IconRefresh class="size-3.5" />
              </Button>
            </div>
            <div class="max-h-[65vh] divide-y overflow-auto">
              <Show
                when={!sessions.loading}
                fallback={<p class="p-4 text-sm text-muted-foreground">{t('common.loading')}</p>}
              >
                <Show
                  when={sessions()?.items.length}
                  fallback={<p class="p-4 text-sm text-muted-foreground">{t('opname.noSessions')}</p>}
                >
                  <For each={sessions()?.items}>
                    {(s) => (
                      <button
                        type="button"
                        class="w-full px-4 py-3 text-left transition-colors hover:bg-muted/60"
                        classList={{ 'bg-muted': activeSession()?.id === s.id && !creatingNew() }}
                        onClick={() => void openSession(s.id)}
                      >
                        <div class="flex items-center justify-between gap-2">
                          <span class="font-mono text-xs font-semibold">
                            {s.opname_order_number || `#${s.id}`}
                          </span>
                          <Badge variant={submitBadge(s).variant} class="text-[11px]">
                            {submitBadge(s).label}
                          </Badge>
                        </div>
                        <div class="mt-0.5 flex items-center justify-between gap-2 text-xs text-muted-foreground">
                          <span class="truncate">{s.account_name} / {s.database_alias}</span>
                          <Show when={s.locked_by}>
                            <span class="shrink-0 font-mono text-[11px]">{s.locked_by}</span>
                          </Show>
                        </div>
                      </button>
                    )}
                  </For>
                </Show>
              </Show>
            </div>
          </aside>

          {/* Main Area: Either New Session Setup or Active Opname Manifest */}
          <section class="min-w-0 space-y-4">
            <Show
              when={!creatingNew() && activeSession()}
              fallback={
                <div class="rounded-lg border bg-card p-5 space-y-5">
                  <div class="flex flex-wrap items-center justify-between gap-2 border-b pb-3">
                    <div>
                      <h2 class="text-lg font-semibold">{t('opname.createTitle')}</h2>
                      <p class="text-sm text-muted-foreground">{t('opname.createDesc')}</p>
                    </div>
                    <Show when={activeSession()}>
                      <Button variant="ghost" size="sm" onClick={() => setCreatingNew(false)}>
                        {t('common.cancel')}
                      </Button>
                    </Show>
                  </div>

                  {/* Account / Database Picker */}
                  <div class="grid gap-4 md:grid-cols-2">
                    <label class="grid gap-1.5 text-sm font-medium">
                      <span>{t('opname.accountLabel')}</span>
                      <select
                        class="h-9 rounded-md border bg-background px-3 text-sm"
                        value={selectedAccountKey()}
                        onChange={(e) => setSelectedAccountKey(e.currentTarget.value)}
                      >
                        <option value="">{t('opname.selectAccountPlaceholder')}</option>
                        <For each={accounts()?.items}>
                          {(acc) => (
                            <option value={`${acc.id}:${acc.database_id}`} disabled={!acc.connected}>
                              {acc.name} ({acc.provider}) / {acc.database_alias}
                              {acc.connected ? '' : ` — ${t('opname.disconnected')}`}
                            </option>
                          )}
                        </For>
                      </select>
                    </label>

                    <div class="grid gap-1.5 text-sm font-medium">
                      <span>{t('opname.startModeLabel')}</span>
                      <div class="inline-flex h-9 rounded-md border bg-muted p-0.5">
                        <button
                          type="button"
                          class="flex-1 rounded-sm px-3 text-xs font-medium transition-colors"
                          classList={{ 'bg-background shadow-sm': startMode() === 'order', 'text-muted-foreground': startMode() !== 'order' }}
                          onClick={() => setStartMode('order')}
                        >
                          {t('opname.modeOrder')}
                        </button>
                        <button
                          type="button"
                          class="flex-1 rounded-sm px-3 text-xs font-medium transition-colors"
                          classList={{ 'bg-background shadow-sm': startMode() === 'warehouse', 'text-muted-foreground': startMode() !== 'warehouse' }}
                          onClick={() => setStartMode('warehouse')}
                        >
                          {t('opname.modeWarehouse')}
                        </button>
                      </div>
                    </div>
                  </div>

                  {/* Mode-specific Selector */}
                  <Show
                    when={startMode() === 'order'}
                    fallback={
                      <div class="space-y-2">
                        <div class="flex items-center justify-between gap-2">
                          <label class="text-sm font-medium">
                            {t('opname.warehouseLabel')}{' '}
                            <Show when={warehousesRestricted()}>
                              <Badge variant="outline" class="ml-1 text-[11px]">{t('opname.restrictedBadge')}</Badge>
                            </Show>
                          </label>
                          <Show when={canManageWarehouseScopes() && selectedAccount()?.connected}>
                            <Button variant="ghost" size="sm" class="h-7 text-xs" onClick={() => void openWarehouseScopeEditor()}>
                              {t('opname.manageWarehouseScopes')}
                            </Button>
                          </Show>
                        </div>
                        <select
                          class="h-9 w-full rounded-md border bg-background px-3 text-sm"
                          value={selectedWarehouseId()}
                          onChange={(e) => setSelectedWarehouseId(Number(e.currentTarget.value))}
                        >
                          <option value={0}>{t('opname.selectWarehousePlaceholder')}</option>
                          <For each={warehouses()}>
                            {(w) => <option value={w.id}>{w.name}</option>}
                          </For>
                        </select>
                      </div>
                    }
                  >
                    <div class="space-y-2">
                      <div class="flex items-center justify-between gap-2">
                        <label class="text-sm font-medium">{t('opname.orderLabel')}</label>
                        <Show when={canManageWarehouseScopes() && selectedAccount()?.connected}>
                          <Button variant="ghost" size="sm" class="h-7 text-xs" onClick={() => void openWarehouseScopeEditor()}>
                            {t('opname.manageWarehouseScopes')}
                          </Button>
                        </Show>
                      </div>
                      <select
                        class="h-9 w-full rounded-md border bg-background px-3 text-sm"
                        value={selectedOrderId()}
                        onChange={(e) => setSelectedOrderId(Number(e.currentTarget.value))}
                      >
                        <option value={0}>{t('opname.selectOrderPlaceholder')}</option>
                        <For each={orders()}>
                          {(o) => (
                            <option value={o.id}>
                              {o.number} · {o.date} {o.statusName ? `(${o.statusName})` : ''}
                            </option>
                          )}
                        </For>
                      </select>
                    </div>
                  </Show>

                  {/* Admin Warehouse Scope Editor */}
                  <Show when={editingScopes()}>
                    <div class="rounded-md border bg-muted/40 p-3 space-y-2">
                      <div class="flex items-center justify-between">
                        <span class="text-xs font-semibold">{t('opname.scopeEditorTitle')}</span>
                        <span class="text-xs text-muted-foreground">{t('opname.scopeEditorHint')}</span>
                      </div>
                      <div class="flex flex-wrap gap-3">
                        <For each={allAccountWarehouses()}>
                          {(w) => (
                            <label class="flex items-center gap-1.5 text-sm">
                              <input
                                type="checkbox"
                                checked={scopeCheckedIds().includes(w.id)}
                                onChange={(e) => {
                                  const checked = e.currentTarget.checked;
                                  setScopeCheckedIds((prev) => (checked ? [...prev, w.id] : prev.filter((id) => id !== w.id)));
                                }}
                              />
                              <span>{w.name}</span>
                            </label>
                          )}
                        </For>
                      </div>
                      <div class="flex gap-2 pt-1">
                        <Button size="sm" disabled={busy()} onClick={() => void saveWarehouseScopes()}>
                          {t('common.save')}
                        </Button>
                        <Button size="sm" variant="outline" onClick={() => setEditingScopes(false)}>
                          {t('common.cancel')}
                        </Button>
                      </div>
                    </div>
                  </Show>

                  <div class="grid gap-4 md:grid-cols-2">
                    <label class="grid gap-1.5 text-sm font-medium">
                      <span>{t('opname.notesLabel')}</span>
                      <input
                        type="text"
                        class="h-9 rounded-md border bg-background px-3 text-sm"
                        placeholder={t('opname.notesPlaceholder')}
                        value={newNotes()}
                        onInput={(e) => setNewNotes(e.currentTarget.value)}
                      />
                    </label>

                    <Show when={canReview()}>
                      <div class="flex items-end pb-1.5">
                        <label class="flex items-center gap-2 text-sm font-medium">
                          <input
                            type="checkbox"
                            checked={newBlindMode()}
                            onChange={(e) => setNewBlindMode(e.currentTarget.checked)}
                          />
                          <span>{t('opname.blindModeCreateLabel')}</span>
                        </label>
                      </div>
                    </Show>
                  </div>

                  <div class="flex justify-end gap-2 pt-2">
                    <Button disabled={busy()} onClick={() => void handleCreateSession()}>
                      <IconClipboardCheck class="mr-1.5 size-4" />
                      {busy() ? t('common.loading') : t('opname.startButton')}
                    </Button>
                  </div>
                </div>
              }
            >
              {(sessionAccessor) => {
                const sess = () => sessionAccessor();
                return (
                  <div class="space-y-4">
                    {/* Active Session Manifest Bar */}
                    <div class="rounded-lg border bg-card p-4 space-y-3">
                      <div class="flex flex-wrap items-start justify-between gap-3">
                        <div>
                          <div class="flex flex-wrap items-center gap-2">
                            <h2 class="text-lg font-semibold tracking-tight">
                              {sess().opname_order_number ? `${sess().opname_order_number} · ` : ''}
                              {sess().warehouse_name}
                            </h2>
                            <Badge variant={submitBadge(sess()).variant}>
                              {submitBadge(sess()).label}
                            </Badge>
                            <Badge variant={sess().blind_mode ? 'outline' : 'secondary'} class="gap-1">
                              <Show when={sess().blind_mode} fallback={<IconEye class="size-3.5" />}>
                                <IconEyeOff class="size-3.5" />
                              </Show>
                              {sess().blind_mode ? t('opname.blindOn') : t('opname.blindOff')}
                            </Badge>
                            <Badge variant={sess().is_lock_owner ? 'outline' : 'error'} class="gap-1 font-mono text-[11px]">
                              <Show when={sess().is_lock_owner} fallback={<IconLock class="size-3" />}>
                                <IconLockOpen class="size-3" />
                              </Show>
                              {sess().is_lock_owner ? t('opname.lockHeld') : `${t('opname.lockedBy')} ${sess().locked_by}`}
                            </Badge>
                          </div>
                          <p class="mt-1 text-xs text-muted-foreground">
                            {sess().account_name} / {sess().database_alias} · {sess().trans_date}
                          </p>
                        </div>

                        {/* Toolbar Actions */}
                        <div class="flex flex-wrap items-center gap-2">
                          <Show when={!sess().is_lock_owner && sess().status === 'active' && canWrite()}>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void handleTakeOver()}>
                              <IconLockOpen class="mr-1.5 size-4" />
                              {t('opname.takeOver')}
                            </Button>
                          </Show>

                          <Show when={canReview()}>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void handleToggleBlindMode()}>
                              <Show when={sess().blind_mode} fallback={<IconEyeOff class="mr-1.5 size-4" />}>
                                <IconEye class="mr-1.5 size-4" />
                              </Show>
                              {sess().blind_mode ? t('opname.revealStock') : t('opname.enableBlind')}
                            </Button>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void handleRefreshStock(0)}>
                              <IconRefresh class="mr-1.5 size-4" />
                              {t('opname.refreshStock')}
                            </Button>
                          </Show>

                          <Show when={sess().is_lock_owner && canWrite() && (sess().submit_status === 'draft' || sess().submit_status === 'submit_failed')}>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void handleToggleComplete()}>
                              <IconCheck class="mr-1.5 size-4" />
                              {sess().status === 'active' ? t('opname.markCompleted') : t('opname.reopenSession')}
                            </Button>
                          </Show>

                          <Button size="sm" variant={eventsOpen() ? 'secondary' : 'outline'} onClick={() => void handleToggleEvents()}>
                            <IconHistory class="mr-1.5 size-4" />
                            {t('opname.submitFlow.eventsBtn', { count: scanEvents().length })}
                          </Button>

                          <Show when={canExport()}>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void triggerExport('full')}>
                              <IconDownload class="mr-1.5 size-4" />
                              {t('opname.exportFull')}
                            </Button>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void triggerExport('incremental')}>
                              <IconDownload class="mr-1.5 size-4" />
                              {t('opname.exportIncremental')}
                            </Button>
                          </Show>
                        </div>
                      </div>

                      {/* Direct Submit Control Strip */}
                      <div class="flex flex-wrap items-center justify-between gap-3 rounded-md border bg-muted/30 px-3 py-2.5 text-sm">
                        <div class="flex flex-wrap items-center gap-2">
                          <Show when={sess().opname_order_id <= 0 && editable()}>
                            <span class="text-xs text-muted-foreground">{t('opname.submitFlow.linkOrderPrompt')}</span>
                            <Button size="sm" variant="outline" class="h-8 text-xs" disabled={busy()} onClick={() => void handleOpenBindOrder()}>
                              <IconLink class="mr-1.5 size-3.5" />
                              {t('opname.submitFlow.linkOrderBtn')}
                            </Button>
                          </Show>

                          <Show when={(sess().submit_status === 'draft' || sess().submit_status === 'submit_failed' || sess().submit_status === 'reviewed') && canReview()}>
                            <label class="flex items-center gap-1.5 text-xs font-medium">
                              <span class="text-muted-foreground">{t('opname.submitFlow.numberingLabel')}</span>
                              <select
                                class="h-8 rounded border bg-background px-2 text-xs"
                                disabled={sess().submit_status === 'reviewed'}
                                value={selectedNumberingId()}
                                onChange={(e) => setSelectedNumberingId(Number(e.currentTarget.value))}
                              >
                                <option value={0}>{t('opname.submitFlow.selectNumberingPlaceholder')}</option>
                                <For each={numberingOptions()}>
                                  {(opt) => <option value={opt.id}>{opt.name}</option>}
                                </For>
                              </select>
                            </label>
                          </Show>
                        </div>

                        <div class="flex flex-wrap items-center gap-2">
                          <Show when={(sess().submit_status === 'draft' || sess().submit_status === 'submit_failed') && canReview()}>
                            <Button size="sm" variant="secondary" disabled={busy()} onClick={() => void handleReviewSession()}>
                              <IconClipboardCheck class="mr-1.5 size-4" />
                              {t('opname.submitFlow.reviewBtn')}
                            </Button>
                          </Show>
                          <Show when={sess().submit_status === 'reviewed' && canReview()}>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void handleReopenToDraft()}>
                              {t('opname.submitFlow.reopenDraftBtn')}
                            </Button>
                          </Show>
                          <Show when={sess().submit_status === 'reviewed' && canSubmit()}>
                            <Button size="sm" disabled={busy()} onClick={() => void handleSubmitSession(false)}>
                              <IconSend class="mr-1.5 size-4" />
                              {t('opname.submitFlow.submitBtn')}
                            </Button>
                          </Show>
                          <Show when={(sess().submit_status === 'submit_unknown' || sess().submit_status === 'submitting') && canSubmit()}>
                            <Button size="sm" variant="outline" disabled={busy()} onClick={() => void handleReconcileSession()}>
                              <IconRefresh class="mr-1.5 size-4" />
                              {t('opname.submitFlow.reconcileBtn')}
                            </Button>
                          </Show>
                        </div>
                      </div>

                      {/* Bind Perintah Stok Opname Picker */}
                      <Show when={bindOrderOpen()}>
                        <div class="flex flex-wrap items-center gap-2 rounded-md border bg-background p-3">
                          <select
                            class="h-8 flex-1 min-w-56 rounded border bg-background px-2 text-xs"
                            value={bindOrderId()}
                            onChange={(e) => setBindOrderId(Number(e.currentTarget.value))}
                          >
                            <option value={0}>{t('opname.selectOrderPlaceholder')}</option>
                            <For each={bindOrders()}>
                              {(o) => <option value={o.id}>{o.number} · {o.date} {o.statusName ? `(${o.statusName})` : ''}</option>}
                            </For>
                          </select>
                          <Button size="sm" class="h-8" disabled={busy() || bindOrderId() <= 0} onClick={() => void handleBindOrder()}>
                            {t('opname.submitFlow.linkOrderAction')}
                          </Button>
                          <Button size="sm" variant="outline" class="h-8" onClick={() => setBindOrderOpen(false)}>
                            {t('common.cancel')}
                          </Button>
                        </div>
                      </Show>

                      {/* Accurate Submission Result / Warning / Error Banners */}
                      <Show when={sess().submit_status === 'submitted' && sess().accurate_result_number}>
                        <div class="rounded-md border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-sm text-emerald-700 dark:text-emerald-300">
                          {t('opname.submitFlow.submittedBanner', { number: sess().accurate_result_number })}
                        </div>
                      </Show>
                      <Show when={submitWarningMsgs().length > 0 && sess().submit_status === 'reviewed'}>
                        <div class="rounded-md border border-amber-500/50 bg-amber-500/10 p-3 text-sm space-y-2">
                          <div class="font-medium text-amber-700 dark:text-amber-300">{t('opname.submitFlow.warningBannerTitle')}</div>
                          <ul class="list-disc pl-5 text-xs space-y-0.5">
                            <For each={submitWarningMsgs()}>{(m) => <li>{m}</li>}</For>
                          </ul>
                          <Show when={canSubmit()}>
                            <Button size="sm" disabled={busy()} onClick={() => void handleSubmitSession(true)}>
                              {t('opname.submitFlow.confirmWarningBtn')}
                            </Button>
                          </Show>
                        </div>
                      </Show>
                      <Show when={sess().submit_error && submitWarningMsgs().length === 0}>
                        <Alert variant="destructive">
                          <IconAlertTriangle class="size-4" />
                          <AlertTitle>{submitBadge(sess()).label}</AlertTitle>
                          <AlertDescription>{sess().submit_error}</AlertDescription>
                        </Alert>
                      </Show>

                      {/* Collapsible Scan Activity Log */}
                      <Show when={eventsOpen()}>
                        <div class="rounded-md border bg-background p-3 space-y-2">
                          <div class="flex items-center justify-between">
                            <span class="text-xs font-semibold">{t('opname.submitFlow.eventsTitle')}</span>
                            <button type="button" onClick={() => setEventsOpen(false)}>
                              <IconX class="size-4" />
                            </button>
                          </div>
                          <Show
                            when={scanEvents().length > 0}
                            fallback={<p class="text-xs text-muted-foreground">{t('opname.submitFlow.eventsEmpty')}</p>}
                          >
                            <div class="max-h-44 overflow-auto divide-y text-xs">
                              <For each={scanEvents()}>
                                {(ev) => (
                                  <div class="flex flex-wrap items-center justify-between gap-2 py-1.5 font-mono">
                                    <span>
                                      <span class="font-semibold">{ev.item_no}</span> ({ev.unit_name}) +{fmtQty(ev.delta_qty)}
                                      <Show when={ev.scanned_code && ev.scanned_code !== ev.item_no}>
                                        <span class="text-muted-foreground"> [{ev.scanned_code}]</span>
                                      </Show>
                                    </span>
                                    <span class="text-muted-foreground">{ev.actor} · {ev.created_at}</span>
                                  </div>
                                )}
                              </For>
                            </div>
                          </Show>
                        </div>
                      </Show>

                      {/* Pre-Export SN/Batch Warning Banner */}
                      <Show when={exportWarnings()}>
                        {(w) => (
                          <div class="rounded-md border border-amber-500/50 bg-amber-500/10 p-3 text-sm space-y-2">
                            <div class="flex items-start justify-between gap-2">
                              <div class="font-medium text-amber-700 dark:text-amber-300">
                                {t('opname.export.warningTitle')} ({w().rowCount} {t('opname.export.rows')})
                              </div>
                              <button type="button" onClick={() => setExportWarnings(null)}>
                                <IconX class="size-4" />
                              </button>
                            </div>
                            <ul class="list-disc pl-5 text-xs space-y-0.5 text-muted-foreground">
                              <For each={w().warnings}>{(msg) => <li>{msg}</li>}</For>
                            </ul>
                            <div class="flex gap-2">
                              <Button size="sm" onClick={() => void downloadExport(sess().id, w().mode)}>
                                {t('opname.export.downloadAnyway')}
                              </Button>
                              <Button size="sm" variant="outline" onClick={() => setExportWarnings(null)}>
                                {t('common.cancel')}
                              </Button>
                            </div>
                          </div>
                        )}
                      </Show>

                      {/* Scanner Input Bar */}
                      <div class="relative pt-1">
                        <div class="flex flex-wrap items-center gap-2">
                          <div class="relative flex-1 min-w-64">
                            <IconBarcode class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                            <input
                              ref={scanInputEl}
                              type="text"
                              disabled={!editable()}
                              class="h-10 w-full rounded-md border bg-background pl-9 pr-3 font-mono text-sm focus:outline-none focus:ring-2 focus:ring-ring disabled:opacity-50"
                              placeholder={editable() ? t('opname.scanPlaceholder') : t('opname.readOnlyScanHint')}
                              value={scanCode()}
                              onInput={(e) => {
                                const val = e.currentTarget.value;
                                setScanCode(val);
                                triggerAutocomplete(val);
                              }}
                              onKeyDown={handleScanKeyDown}
                              autocomplete="off"
                            />
                            {/* Arrow+Enter Autocomplete Popup */}
                            <Show when={popupOpen() && candidates().length > 0}>
                              <div class="absolute left-0 right-0 top-full z-30 mt-1 max-h-72 overflow-auto rounded-md border bg-popover shadow-md">
                                <For each={candidates()}>
                                  {(cand, i) => (
                                    <button
                                      type="button"
                                      class="flex w-full items-center justify-between gap-3 border-b last:border-b-0 px-3 py-2 text-left text-sm transition-colors hover:bg-muted"
                                      classList={{ 'bg-muted font-medium': highlightIdx() === i() }}
                                      onMouseEnter={() => setHighlightIdx(i())}
                                      onClick={() => void commitScan({ accurate_item_id: cand.id })}
                                    >
                                      <div class="min-w-0">
                                        <span class="font-mono text-xs font-semibold mr-2">{cand.no}</span>
                                        <span class="truncate">{cand.name}</span>
                                      </div>
                                      <div class="flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">
                                        <Show when={cand.manageSN}>
                                          <Badge variant="outline" class="text-[10px]">
                                            {cand.serialNumberType === 'BATCH' ? 'Batch' : 'SN'}
                                          </Badge>
                                        </Show>
                                        <span class="font-mono">{cand.units?.[0]?.unitName ?? 'PCS'}</span>
                                      </div>
                                    </button>
                                  )}
                                </For>
                              </div>
                            </Show>
                          </div>
                          <Button
                            type="button"
                            disabled={!editable() || scanBusy() || !scanCode().trim()}
                            onClick={() => void commitScan({ code: scanCode().trim() })}
                          >
                            <IconSearch class="mr-1.5 size-4" />
                            {t('opname.scanAddBtn')}
                          </Button>
                          <Show when={pendingScans() > 0}>
                            <Badge variant="outline" class="font-mono text-xs">
                              Syncing ({pendingScans()})…
                            </Badge>
                          </Show>
                        </div>

                        <Show when={scanBanner()}>
                          {(b) => (
                            <div
                              class="mt-2 rounded-md border px-3 py-1.5 font-mono text-xs tabular-nums"
                              classList={{
                                'border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300': b().tone === 'ok',
                                'border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-300': b().tone === 'warn',
                                'border-red-500/40 bg-red-500/10 text-red-700 dark:text-red-300': b().tone === 'err',
                              }}
                            >
                              {b().text}
                            </div>
                          )}
                        </Show>
                      </div>
                    </div>

                    {/* Filter Tabs + Table Search */}
                    <div class="rounded-lg border bg-card">
                      <div class="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2.5">
                        <div class="flex flex-wrap items-center gap-1">
                          {(
                            [
                              ['all', `${t('opname.tabs.all')} (${summaryCounts().total})`],
                              ['counted', `${t('opname.tabs.counted')} (${summaryCounts().counted})`],
                              ['uncounted', `${t('opname.tabs.uncounted')} (${summaryCounts().uncounted})`],
                              ...(sess().can_view_book_stock
                                ? ([
                                    ['shortage', `${t('opname.tabs.shortage')} (${summaryCounts().shortage})`],
                                    ['overage', `${t('opname.tabs.overage')} (${summaryCounts().overage})`],
                                    ['matched', t('opname.tabs.matched')],
                                  ] as [FilterTab, string][])
                                : []),
                            ] as [FilterTab, string][]
                          ).map(([key, label]) => (
                            <button
                              type="button"
                              class="rounded-md px-2.5 py-1 text-xs font-medium tabular-nums transition-colors"
                              classList={{
                                'bg-primary text-primary-foreground': filterTab() === key,
                                'text-muted-foreground hover:bg-muted': filterTab() !== key,
                              }}
                              onClick={() => {
                                setFilterTab(key);
                                setTablePage(1);
                              }}
                            >
                              {label}
                            </button>
                          ))}
                        </div>

                        <div class="flex items-center gap-2">
                          <input
                            type="text"
                            class="h-8 w-52 rounded-md border bg-background px-2.5 text-xs"
                            placeholder={t('opname.filterPlaceholder')}
                            value={tableSearch()}
                            onInput={(e) => {
                              setTableSearch(e.currentTarget.value);
                              setTablePage(1);
                            }}
                          />
                        </div>
                      </div>

                      {/* Manifest Table */}
                      <div class="overflow-x-auto">
                        <table class="w-full text-sm">
                          <thead class="border-b bg-muted/40 text-xs text-muted-foreground">
                            <tr>
                              <th class="px-3 py-2.5 text-left font-medium">{t('opname.cols.item')}</th>
                              <th class="px-3 py-2.5 text-left font-medium w-28">{t('opname.cols.unit')}</th>
                              <th class="px-3 py-2.5 text-right font-medium w-44">{t('opname.cols.counted')}</th>
                              <Show when={sess().can_view_book_stock}>
                                <th class="px-3 py-2.5 text-right font-medium w-28">{t('opname.cols.bookStock')}</th>
                                <th class="px-3 py-2.5 text-right font-medium w-24">{t('opname.cols.variance')}</th>
                              </Show>
                              <th class="px-3 py-2.5 text-left font-medium min-w-44">{t('opname.cols.notes')}</th>
                              <th class="px-3 py-2.5 text-right font-medium w-36">{t('opname.cols.actions')}</th>
                            </tr>
                          </thead>
                          <tbody class="divide-y">
                            <Show
                              when={pagedLines().length > 0}
                              fallback={
                                <tr>
                                  <td colSpan={sess().can_view_book_stock ? 7 : 5} class="px-4 py-8 text-center text-sm text-muted-foreground">
                                    {t('opname.emptyLines')}
                                  </td>
                                </tr>
                              }
                            >
                              <For each={pagedLines()}>
                                {(line) => {
                                  const serialSum = () => line.serials.reduce((acc, x) => acc + x.quantity, 0);
                                  const snIncomplete = () => line.manage_sn && line.counted_qty > 0 && serialSum() !== line.counted_qty;
                                  return (
                                    <>
                                      <tr class="hover:bg-muted/30">
                                        <td class="px-3 py-2">
                                          <div class="flex flex-wrap items-center gap-1.5">
                                            <span class="font-mono text-xs font-semibold">{line.item_no}</span>
                                            <Show when={line.manage_sn}>
                                              <Badge
                                                variant="outline"
                                                class="font-mono text-[10px] tabular-nums"
                                                classList={{
                                                  'border-amber-500/60 text-amber-600 dark:text-amber-400': snIncomplete(),
                                                  'border-emerald-500/60 text-emerald-600 dark:text-emerald-400': line.counted_qty > 0 && !snIncomplete(),
                                                }}
                                              >
                                                {line.serial_number_type === 'BATCH' ? 'Batch' : 'SN'} {fmtQty(serialSum())}/{fmtQty(line.counted_qty)}
                                              </Badge>
                                            </Show>
                                            <Show when={line.exported_qty > 0}>
                                              <Badge variant="secondary" class="font-mono text-[10px] tabular-nums">
                                                Exp: {fmtQty(line.exported_qty)}
                                              </Badge>
                                            </Show>
                                          </div>
                                          <div class="text-xs text-muted-foreground">{line.item_name}</div>
                                        </td>

                                        <td class="px-3 py-2">
                                          <select
                                            disabled={!editable()}
                                            class="h-8 w-full rounded border bg-background px-2 font-mono text-xs disabled:opacity-60"
                                            value={line.unit_name}
                                            onChange={(e) => {
                                              const chosen = line.available_units.find((u) => u.unitName === e.currentTarget.value);
                                              if (chosen) {
                                                void patchLine(line, { unit_id: chosen.unitId, unit_name: chosen.unitName, unit_ratio: chosen.ratio });
                                              }
                                            }}
                                          >
                                            <For each={line.available_units}>
                                              {(u) => (
                                                <option value={u.unitName}>
                                                  {u.unitName}
                                                  {u.ratio > 1 ? ` (×${u.ratio})` : ''}
                                                </option>
                                              )}
                                            </For>
                                          </select>
                                        </td>

                                        <td class="px-3 py-2">
                                          <div class="flex items-center justify-end gap-1">
                                            <button
                                              type="button"
                                              disabled={!editable() || line.counted_qty <= 0}
                                              class="flex size-7 items-center justify-center rounded border hover:bg-muted disabled:opacity-40"
                                              onClick={() => void patchLine(line, { counted_qty: Math.max(0, line.counted_qty - 1) })}
                                            >
                                              <IconMinus class="size-3.5" />
                                            </button>
                                            <input
                                              type="number"
                                              min="0"
                                              step="any"
                                              disabled={!editable()}
                                              class="h-7 w-20 rounded border bg-background px-1.5 text-right font-mono text-xs tabular-nums [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none disabled:opacity-60"
                                              value={line.counted_qty}
                                              onChange={(e) => {
                                                const v = Number(e.currentTarget.value);
                                                if (!Number.isNaN(v) && v >= 0) {
                                                  void patchLine(line, { counted_qty: v });
                                                }
                                              }}
                                            />
                                            <button
                                              type="button"
                                              disabled={!editable()}
                                              class="flex size-7 items-center justify-center rounded border hover:bg-muted disabled:opacity-40"
                                              onClick={() => void patchLine(line, { counted_qty: line.counted_qty + 1 })}
                                            >
                                              <IconPlus class="size-3.5" />
                                            </button>
                                          </div>
                                        </td>

                                        <Show when={sess().can_view_book_stock}>
                                          <td class="px-3 py-2 text-right font-mono text-xs tabular-nums">
                                            <div class="inline-flex items-center gap-1">
                                              <span>{fmtQty(line.book_qty)}</span>
                                              <Show when={canReview()}>
                                                <button
                                                  type="button"
                                                  title={line.stock_fetched_at ? `Fetched: ${line.stock_fetched_at}` : t('opname.refreshStock')}
                                                  class="text-muted-foreground hover:text-foreground"
                                                  onClick={() => void handleRefreshStock(line.accurate_item_id)}
                                                >
                                                  <IconRefresh class="size-3" />
                                                </button>
                                              </Show>
                                            </div>
                                          </td>
                                          <td
                                            class="px-3 py-2 text-right font-mono text-xs font-semibold tabular-nums"
                                            classList={{
                                              'text-red-600 dark:text-red-400': (line.variance ?? 0) < 0,
                                              'text-amber-600 dark:text-amber-400': (line.variance ?? 0) > 0,
                                              'text-emerald-600 dark:text-emerald-400': line.variance === 0,
                                            }}
                                          >
                                            {line.variance !== null && line.variance > 0 ? `+${fmtQty(line.variance)}` : fmtQty(line.variance)}
                                          </td>
                                        </Show>

                                        <td class="px-3 py-2">
                                          <input
                                            type="text"
                                            disabled={!editable()}
                                            class="h-7 w-full rounded border bg-background px-2 text-xs disabled:opacity-60"
                                            placeholder={t('opname.lineNotePlaceholder')}
                                            value={line.notes}
                                            onChange={(e) => void patchLine(line, { notes: e.currentTarget.value })}
                                          />
                                        </td>

                                        <td class="px-3 py-2 text-right">
                                          <Show when={line.manage_sn || line.serials.length > 0} fallback={<span class="text-xs text-muted-foreground">—</span>}>
                                            <Button
                                              size="sm"
                                              variant={openSerialLineId() === line.id ? 'secondary' : 'outline'}
                                              class="h-7 px-2 text-xs"
                                              onClick={() => void openSerialDrawer(line)}
                                            >
                                              {t('opname.serialBatchBtn')}
                                              <Show when={line.serials.length > 0}>
                                                <span class="ml-1 font-mono tabular-nums">({line.serials.length})</span>
                                              </Show>
                                            </Button>
                                          </Show>
                                        </td>
                                      </tr>

                                      {/* Opt-in Inline Serial/Batch Drawer */}
                                      <Show when={openSerialLineId() === line.id}>
                                        <tr class="bg-muted/30">
                                          <td colSpan={sess().can_view_book_stock ? 7 : 5} class="px-4 py-3">
                                            <div class="space-y-3">
                                              <div class="flex flex-wrap items-center justify-between gap-2">
                                                <div class="text-xs font-semibold">
                                                  {line.serial_number_type === 'BATCH' ? t('opname.serialDrawer.batchTitle') : t('opname.serialDrawer.snTitle')} — {line.item_no}
                                                </div>
                                                <Show when={accurateSerialHints().length > 0}>
                                                  <div class="flex flex-wrap items-center gap-1 text-[11px] text-muted-foreground">
                                                    <span>{t('opname.serialDrawer.inAccurate')}:</span>
                                                    <For each={accurateSerialHints().slice(0, 8)}>
                                                      {(hint) => (
                                                        <button
                                                          type="button"
                                                          disabled={!editable()}
                                                          class="rounded border bg-background px-1.5 py-0.5 font-mono hover:bg-muted"
                                                          onClick={() => {
                                                            setNewSerialCode(hint.number);
                                                            setNewSerialQty(hint.remainingStock || 1);
                                                            setNewSerialExp(hint.expiredDate ?? '');
                                                            addSerialDraft(line);
                                                          }}
                                                        >
                                                          {hint.number} ({fmtQty(hint.remainingStock)})
                                                        </button>
                                                      )}
                                                    </For>
                                                  </div>
                                                </Show>
                                              </div>

                                              <Show when={serialErr()}>
                                                <p class="text-xs text-destructive">{serialErr()}</p>
                                              </Show>

                                              <Show when={editable()}>
                                                <div class="flex flex-wrap items-center gap-2">
                                                  <input
                                                    type="text"
                                                    class="h-8 flex-1 min-w-44 rounded border bg-background px-2.5 font-mono text-xs"
                                                    placeholder={t('opname.serialDrawer.scanPlaceholder')}
                                                    value={newSerialCode()}
                                                    onInput={(e) => setNewSerialCode(e.currentTarget.value)}
                                                    onKeyDown={(e) => {
                                                      if (e.key === 'Enter') {
                                                        e.preventDefault();
                                                        addSerialDraft(line);
                                                      }
                                                    }}
                                                  />
                                                  <Show when={line.serial_number_type === 'BATCH'}>
                                                    <input
                                                      type="number"
                                                      min="0.01"
                                                      step="any"
                                                      class="h-8 w-20 rounded border bg-background px-2 text-right font-mono text-xs tabular-nums [appearance:textfield] [&::-webkit-outer-spin-button]:appearance-none [&::-webkit-inner-spin-button]:appearance-none"
                                                      value={newSerialQty()}
                                                      onInput={(e) => setNewSerialQty(Number(e.currentTarget.value) || 1)}
                                                    />
                                                    <input
                                                      type="text"
                                                      class="h-8 w-28 rounded border bg-background px-2 font-mono text-xs"
                                                      placeholder="DD/MM/YYYY"
                                                      value={newSerialExp()}
                                                      onInput={(e) => setNewSerialExp(e.currentTarget.value)}
                                                    />
                                                  </Show>
                                                  <Button size="sm" variant="outline" class="h-8" onClick={() => addSerialDraft(line)}>
                                                    {t('opname.serialDrawer.addBtn')}
                                                  </Button>
                                                </div>
                                              </Show>

                                              <div class="flex flex-wrap gap-1.5">
                                                <For each={serialDrafts()}>
                                                  {(ser, idx) => (
                                                    <span class="inline-flex items-center gap-1.5 rounded border bg-background px-2 py-1 font-mono text-xs tabular-nums">
                                                      <span>{ser.serial_number}</span>
                                                      <Show when={line.serial_number_type === 'BATCH'}>
                                                        <span class="text-muted-foreground">×{fmtQty(ser.quantity)}</span>
                                                      </Show>
                                                      <Show when={editable()}>
                                                        <button
                                                          type="button"
                                                          class="text-muted-foreground hover:text-destructive"
                                                          onClick={() => setSerialDrafts((prev) => prev.filter((_, i) => i !== idx()))}
                                                        >
                                                          <IconX class="size-3" />
                                                        </button>
                                                      </Show>
                                                    </span>
                                                  )}
                                                </For>
                                              </div>

                                              <Show when={editable()}>
                                                <div class="flex flex-wrap items-center justify-between gap-2 pt-1">
                                                  <label class="flex items-center gap-2 text-xs">
                                                    <input
                                                      type="checkbox"
                                                      checked={serialSyncCount()}
                                                      onChange={(e) => setSerialSyncCount(e.currentTarget.checked)}
                                                    />
                                                    <span>{t('opname.serialDrawer.syncQty')}</span>
                                                  </label>
                                                  <div class="flex gap-2">
                                                    <Button size="sm" variant="outline" class="h-7" onClick={() => setOpenSerialLineId(null)}>
                                                      {t('common.cancel')}
                                                    </Button>
                                                    <Button size="sm" class="h-7" disabled={busy()} onClick={() => void saveSerialDrawer(line)}>
                                                      {t('common.save')}
                                                    </Button>
                                                  </div>
                                                </div>
                                              </Show>
                                            </div>
                                          </td>
                                        </tr>
                                      </Show>
                                    </>
                                  );
                                }}
                              </For>
                            </Show>
                          </tbody>
                        </table>
                      </div>

                      {/* Pagination */}
                      <Show when={totalPages() > 1}>
                        <div class="flex items-center justify-between border-t px-4 py-2 text-xs text-muted-foreground">
                          <span class="tabular-nums">
                            {t('opname.pageInfo', { page: tablePage(), total: totalPages(), count: filteredLines().length })}
                          </span>
                          <div class="flex gap-1.5">
                            <Button
                              size="sm"
                              variant="outline"
                              class="h-7 px-2 text-xs"
                              disabled={tablePage() <= 1}
                              onClick={() => setTablePage((p) => Math.max(1, p - 1))}
                            >
                              {t('common.previous')}
                            </Button>
                            <Button
                              size="sm"
                              variant="outline"
                              class="h-7 px-2 text-xs"
                              disabled={tablePage() >= totalPages()}
                              onClick={() => setTablePage((p) => Math.min(totalPages(), p + 1))}
                            >
                              {t('common.next')}
                            </Button>
                          </div>
                        </div>
                      </Show>
                    </div>
                  </div>
                );
              }}
            </Show>
          </section>
        </div>
      </main>
  );
};
