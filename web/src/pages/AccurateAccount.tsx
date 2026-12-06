import {
  type Component,
  createMemo,
  createResource,
  createSignal,
  For,
  onMount,
	onCleanup,
  Show,
} from 'solid-js';
import { useI18n } from '~/i18n';
import { PermissionGuard, useAuth } from '~/auth';
import * as api from '~/api';
	import type { AccurateAccount as AccurateAccountDTO, AccurateDatabase, AccurateStatus } from '~/types';
	import { pendingChallengeFor, refreshStatus, verifyStatus, refreshDatabases, statusFor, databasesFor, errorFor, handleLogin, handleSelectDatabase, handleLogout } from '~/stores/accurateAuth';
	import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '~/components/ui/dialog';
	import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '~/components/ui/card';
import {
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '~/components/ui/table';
import { DataTable } from '~/components/DataTable';
import { TableSkeleton } from '~/components/TableSkeleton';
import { Button } from '~/components/ui/button';
import { Badge } from '~/components/ui/badge';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Tooltip, TooltipContent, TooltipTrigger } from '~/components/ui/tooltip';
import {
  IconAlertCircle,
  IconCheck,
  IconCloudComputing,
  IconDatabase,
  IconFileText,
  IconInfoCircle,
  IconKey,
  IconLoader2,
  IconPencil,
  IconPlugConnected,
  IconPlugConnectedX,
  IconTrash,
} from '@tabler/icons-solidjs';

export const AccurateAccount: Component = () => {
  const { t } = useI18n();
  const auth = useAuth();

  const [actionError, setActionError] = createSignal<string | null>(null);
  const [actionSuccess, setActionSuccess] = createSignal<string | null>(null);
  const [otp, setOtp] = createSignal('');

	const [accountDialogOpen, setAccountDialogOpen] = createSignal(false);
	const [editingAccount, setEditingAccount] = createSignal<AccurateAccountDTO | null>(null);
	const [accountName, setAccountName] = createSignal('');
	const [accountProvider, setAccountProvider] = createSignal<'web' | 'official'>('web');
	const [accountEnabled, setAccountEnabled] = createSignal(true);
	const [accountEmail, setAccountEmail] = createSignal('');
	const [accountPassword, setAccountPassword] = createSignal('');
	const [accountToken, setAccountToken] = createSignal('');
	const [accountSignature, setAccountSignature] = createSignal('');
	const [clearSignature, setClearSignature] = createSignal(false);
	const [savingAccount, setSavingAccount] = createSignal(false);
	const [deletingAccount, setDeletingAccount] = createSignal<AccurateAccountDTO | null>(null);
	const [accountMutationID, setAccountMutationID] = createSignal<number | null>(null);
	const [selectedAccountID, setSelectedAccountID] = createSignal<number | null>(null);
	const [accountsResource, { refetch: refetchAccounts }] = createResource(
		() => auth.hasPermission('accurate_account:read'),
		async (allowed) => allowed ? await api.getAccurateAccounts() : []
	);
	const selectedAccount = createMemo(() => accountsResource()?.find((account) => account.id === selectedAccountID()));
	const [accountDatabases, setAccountDatabases] = createSignal<AccurateDatabase[]>([]);
	const [accountDetailStatus, setAccountDetailStatus] = createSignal<AccurateStatus>({ enabled: false, connected: false });
	const [accountSessionLoading, setAccountSessionLoading] = createSignal(false);
	const [connectDialogAccountID, setConnectDialogAccountID] = createSignal<number | null>(null);
	const [connectDialogMode, setConnectDialogMode] = createSignal<'connect' | 'switch'>('connect');
	const [selectingDatabaseID, setSelectingDatabaseID] = createSignal<number | null>(null);
	const connectDialogAccount = createMemo(() => accountsResource()?.find((account) => account.id === connectDialogAccountID()) ?? null);
	const connectDialogChallengeID = createMemo(() => {
		const id = connectDialogAccountID();
		return id == null ? null : pendingChallengeFor(id);
	});
	const connectDialogDatabases = createMemo(() => {
		const id = connectDialogAccountID();
		return id == null ? [] : databasesFor(id);
	});
	const connectDialogError = createMemo(() => {
		const id = connectDialogAccountID();
		return id == null ? null : errorFor(id);
	});
	const closeConnectDialog = () => {
		if (accountSessionLoading()) return;
		setConnectDialogAccountID(null);
		setSelectingDatabaseID(null);
		setOtp('');
	};
	const [workstationStatus, setWorkstationStatus] = createSignal<AccurateStatus>();
	const [workstationLoading, setWorkstationLoading] = createSignal(true);
	const [workstationError, setWorkstationError] = createSignal(false);
	let disposed = false;
	onCleanup(() => { disposed = true; });
	type Verification = { state: 'checking' | 'failed' | 'unavailable' | 'not_active' | 'checked'; status?: AccurateStatus };
	const [verificationByAccount, setVerificationByAccount] = createSignal<Record<number, Verification>>({});
	const verificationGenerations = new Map<number, number>();
	const verifyAccount = async (accountID: number) => {
		const active = workstationStatus();
		if (!auth.hasPermission('accurate:read') || active?.accountId !== accountID || active.provider !== 'web' || !active.connected) return;
		const generation = (verificationGenerations.get(accountID) ?? 0) + 1;
		verificationGenerations.set(accountID, generation);
		setVerificationByAccount((all) => ({ ...all, [accountID]: { state: 'checking' } }));
		try {
			const status = await verifyStatus(accountID);
			if (!disposed && verificationGenerations.get(accountID) === generation) setVerificationByAccount((all) => ({ ...all, [accountID]: { state: status.sessionState === 'unverified' ? 'failed' : 'checked', status } }));
		} catch {
			if (!disposed && verificationGenerations.get(accountID) === generation) setVerificationByAccount((all) => ({ ...all, [accountID]: { state: 'failed', status: statusFor(accountID) } }));
		}
	};
	const refreshWorkstation = async (validate = false) => {
		if (!auth.hasPermission('accurate:read')) { setWorkstationLoading(false); return; }
		const status = await refreshStatus();
		if (disposed) return;
		const previousID = workstationStatus()?.accountId;
		if (previousID != null && previousID !== status?.accountId) {
			verificationGenerations.set(previousID, (verificationGenerations.get(previousID) ?? 0) + 1);
			setVerificationByAccount((all) => ({ ...all, [previousID]: { state: 'not_active' } }));
		}
		setWorkstationStatus(status);
		setWorkstationLoading(false);
		setWorkstationError(!status);
		if (status?.accountId && status.provider === 'web') {
			const id = status.accountId;
			if (!status.connected) setVerificationByAccount((all) => ({ ...all, [id]: { state: 'checked', status: statusFor(id) } }));
			if (validate && status.connected) await verifyAccount(id);
		}
	};
	onMount(() => { void refreshWorkstation(true); });
	const verificationFor = (account: AccurateAccountDTO): Verification | undefined => account.provider === 'web' ? verificationByAccount()[account.id] ?? { state: 'not_active' } : undefined;
	const effectiveConnected = (account: AccurateAccountDTO) => account.provider === 'official' ? account.connected : account.enabled && verificationFor(account)?.state === 'checked' && verificationFor(account)?.status?.sessionState === 'valid' && !!verificationFor(account)?.status?.connected;
	const verificationLabel = (verification?: Verification) => {
		if (!verification || verification.state === 'not_active' || verification.state === 'unavailable') return t('accurate.sessionNotChecked');
		if (verification.state === 'checking') return t('accurate.sessionChecking');
		if (verification.state === 'failed') return t('accurate.sessionCheckFailed');
		switch (verification.status?.sessionState) {
		case 'valid': return t('accurate.sessionVerified');
		case 'expired': return t('accurate.sessionExpired');
		case 'unverified': return t('accurate.sessionCheckFailed');
		default: return t('accurate.disconnected');
		}
	};
	const statusLabel = (account: AccurateAccountDTO) => {
		if (account.provider === 'official') return account.connected ? t('accurate.connected') : t('accurate.disconnected');
		if (!account.enabled) return t('accurate.disabled');
		return verificationLabel(verificationFor(account));
	};
	const canConnect = (account: AccurateAccountDTO) => account.enabled && verificationFor(account)?.state !== 'checking';
	const hasDatabaseSession = (account: AccurateAccountDTO) => {
		if (account.provider === 'official') return account.connected;
		const verification = verificationFor(account);
		if (verification?.state === 'checked') return !!verification.status?.connected && verification.status.sessionState === 'valid';
		if (verification?.state === 'not_active') return account.enabled && account.connected;
		return false;
	};
  const clearFeedback = () => {
    setActionError(null);
    setActionSuccess(null);
  };

	const openAccountDialog = (account: AccurateAccountDTO | null = null) => {
		setEditingAccount(account);
		setAccountName(account?.name ?? '');
		setAccountProvider(account?.provider ?? 'web');
		setAccountEnabled(account?.enabled ?? true);
		setAccountEmail(account?.email ?? '');
		setAccountPassword('');
		setAccountToken('');
		setAccountSignature('');
		setClearSignature(false);
		setAccountDialogOpen(true);
	};

	const saveAccount = async (event: SubmitEvent) => {
		event.preventDefault();
		setSavingAccount(true);
		setActionError(null);
		const edited = editingAccount();
		const credentialsChanged = !!edited && (accountEmail() !== edited.email || accountPassword() !== '' || accountToken() !== '' || accountSignature() !== '' || clearSignature());
		try {
			if (editingAccount()) {
				await api.updateAccurateAccount(editingAccount()!.id, {
					name: accountName(), enabled: accountEnabled(), email: accountEmail(),
					password: accountPassword() || undefined, api_token: accountToken() || undefined,
					signature_secret: accountSignature() || undefined, clear_signature_secret: clearSignature(),
				});
			} else {
				await api.createAccurateAccount({
					name: accountName(), provider: accountProvider(), enabled: accountEnabled(), email: accountEmail(),
					password: accountPassword() || undefined, api_token: accountToken() || undefined,
					signature_secret: accountSignature() || undefined,
				});
			}
			if (edited && selectedAccountID() === edited.id && (credentialsChanged || !accountEnabled())) {
				accountViewGeneration++;
				setAccountDetailStatus({ enabled: accountEnabled(), connected: false, accountId: edited.id, accountName: accountName() });
				setAccountDatabases([]);
				if (edited.provider === 'web') setVerificationByAccount((all) => ({ ...all, [edited.id]: edited.is_default && accountEnabled() ? { state: 'checked', status: { enabled: accountEnabled(), connected: false, accountId: edited.id, sessionState: 'disconnected' } } : { state: 'not_active' } }));
			}
			setAccountDialogOpen(false);
			setActionSuccess(t(editingAccount() ? 'accurate.accountUpdated' : 'accurate.accountCreated'));
			await refetchAccounts();
			if (edited?.is_default) await refreshWorkstation(credentialsChanged && accountEnabled());
		} catch (err) {
			setActionError(err instanceof Error ? err.message : t('common.unknownError'));
		} finally { setSavingAccount(false); }
	};

	const activateAccount = async (account: AccurateAccountDTO) => {
		setAccountMutationID(account.id);
		setActionError(null);
		try {
			await api.activateAccurateAccount(account.id);
			await refetchAccounts();
			await refreshWorkstation(true);
			setActionSuccess(t('accurate.accountActivated'));
		} catch (err) { setActionError(err instanceof Error ? err.message : t('common.unknownError')); }
		finally { setAccountMutationID(null); }
	};

	const confirmDeleteAccount = async () => {
		const account = deletingAccount();
		if (!account) return;
		setAccountMutationID(account.id);
		try {
			await api.deleteAccurateAccount(account.id);
			setDeletingAccount(null);
			if (selectedAccountID() === account.id) {
				accountViewGeneration++; setSelectedAccountID(null); setAccountDetailStatus({enabled:false,connected:false}); setAccountDatabases([]);
			}
			await refetchAccounts();
			await refreshWorkstation();
			setActionSuccess(t('accurate.accountDeleted'));
		} catch (err) { setActionError(err instanceof Error ? err.message : t('common.unknownError')); }
		finally { setAccountMutationID(null); }
	};



	let accountViewGeneration = 0;
	const inspectAccount = async (accountID: number) => {
		const generation = ++accountViewGeneration;
		setSelectedAccountID(accountID); setOtp(''); setAccountDatabases([]); setActionError(null);
		setAccountSessionLoading(false);
		const account = accountsResource()?.find((candidate) => candidate.id === accountID);
		const verification = account ? verificationFor(account) : undefined;
		const current = account?.provider === 'official'
			? { ...statusFor(accountID), database: statusFor(accountID).database ?? account.database }
			: verification?.status ?? { enabled: account?.enabled ?? false, connected: false, accountId: accountID, database: account?.database };
		const connected = !!account && (account.provider === 'official' ? account.connected : effectiveConnected(account));
		setAccountDetailStatus({ ...current, connected });
		if (connected) {
			const databases = await refreshDatabases(accountID);
			if (generation === accountViewGeneration && selectedAccountID() === accountID) setAccountDatabases(databases);
		}
	};
	const connectSelectedAccount = async () => {
		const accountID = selectedAccountID(); if (accountID == null) return;
		const generation = accountViewGeneration; clearFeedback(); setAccountSessionLoading(true);
		try {
			const ok = await handleLogin(otp().trim() || undefined, accountID);
			if (generation !== accountViewGeneration || selectedAccountID() !== accountID) return;
			if (!ok) {
				if (pendingChallengeFor(accountID)) {
					setConnectDialogMode('connect');
					setConnectDialogAccountID(accountID);
					return;
				}
				setConnectDialogAccountID(null);
				if (errorFor(accountID)) setActionError(errorFor(accountID));
				return;
			}
			const dbs = databasesFor(accountID);
			const currentStatus = statusFor(accountID);
			if (!currentStatus.connected && dbs.length > 1) {
				setOtp('');
				setAccountDetailStatus(currentStatus);
				setAccountDatabases(dbs);
				await refetchAccounts();
				if (generation !== accountViewGeneration || selectedAccountID() !== accountID) return;
				setConnectDialogMode('connect');
				setConnectDialogAccountID(accountID);
				return;
			}
			setConnectDialogAccountID(null);
			setOtp('');
			await refetchAccounts();
			if (generation !== accountViewGeneration || selectedAccountID() !== accountID) return;
			// Re-read the refetched account so a first-time connect that made the
			// account the workstation default (backend activation) shows online here.
			const refreshedAccount = accountsResource()?.find((candidate) => candidate.id === accountID);
			setAccountDetailStatus(statusFor(accountID)); setAccountDatabases(dbs);
			await refreshWorkstation(refreshedAccount?.is_default === true);
			if (refreshedAccount?.provider === 'web' && !refreshedAccount.is_default) setVerificationByAccount((all) => ({ ...all, [accountID]: { state: 'not_active' } }));
			const alias = currentStatus.database?.alias || dbs[0]?.alias;
			setActionSuccess(alias ? t('accurate.connectedAs', { alias }) : t('accurate.connectedSuccess'));
		} catch (err) {
			if (generation === accountViewGeneration) {
				setConnectDialogAccountID(null);
				setActionError(err instanceof Error ? err.message : t('common.unknownError'));
			}
		}
		finally { if (generation === accountViewGeneration) setAccountSessionLoading(false); }
	};
	const selectDatabaseForAccount = async (accountID: number, databaseID: number) => {
		const generation = accountViewGeneration;
		setActionError(null);
		setActionSuccess(null);
		setAccountSessionLoading(true);
		setSelectingDatabaseID(databaseID);
		try {
			if (await handleSelectDatabase(databaseID, accountID) && generation === accountViewGeneration && selectedAccountID() === accountID) {
				const mode = connectDialogMode();
				setConnectDialogAccountID(null);
				await refetchAccounts();
				if (generation !== accountViewGeneration || selectedAccountID() !== accountID) return;
				// Re-read the refetched account: a first-time connect may have become
				// the workstation default (auto-activated by the backend).
				const refreshedAccount = accountsResource()?.find((candidate) => candidate.id === accountID);
				setAccountDetailStatus(statusFor(accountID)); setAccountDatabases(databasesFor(accountID));
				await refreshWorkstation(refreshedAccount?.is_default === true);
				if (refreshedAccount?.provider === 'web' && !refreshedAccount.is_default) setVerificationByAccount((all) => ({ ...all, [accountID]: { state: 'not_active' } }));
				const chosenAlias = statusFor(accountID).database?.alias || databasesFor(accountID).find((db) => db.id === databaseID)?.alias;
				setActionSuccess(mode === 'switch' ? t('accurate.databaseSwitched') : (chosenAlias ? t('accurate.connectedAs', { alias: chosenAlias }) : t('accurate.connectedSuccess')));
			} else if (errorFor(accountID) && connectDialogAccountID() !== accountID) {
				setActionError(errorFor(accountID));
			}
		} finally {
			if (generation === accountViewGeneration) {
				setAccountSessionLoading(false);
				setSelectingDatabaseID(null);
			}
		}
	};
	const openDatabaseSwitcher = async (account: AccurateAccountDTO) => {
		const generation = ++accountViewGeneration;
		setSelectedAccountID(account.id);
		clearFeedback();
		setConnectDialogMode('switch');
		setConnectDialogAccountID(account.id);
		setAccountSessionLoading(true);
		try {
			const dbs = await refreshDatabases(account.id);
			if (generation === accountViewGeneration && selectedAccountID() === account.id) {
				setAccountDatabases(dbs);
			}
		} finally {
			if (generation === accountViewGeneration) setAccountSessionLoading(false);
		}
	};
	const disconnectSelectedAccount = async () => {
		const accountID = selectedAccountID(); if (accountID == null) return;
		const generation = accountViewGeneration; clearFeedback(); setAccountSessionLoading(true);
		try {
			if (await handleLogout(accountID) && generation === accountViewGeneration && selectedAccountID() === accountID) {
				setAccountDetailStatus(statusFor(accountID)); setAccountDatabases([]); await refetchAccounts();
				const account = accountsResource()?.find((candidate) => candidate.id === accountID);
				if (account?.provider === 'web') setVerificationByAccount((all) => ({ ...all, [accountID]: { state: 'checked', status: statusFor(accountID) } }));
				await refreshWorkstation();
				setActionSuccess(t('accurate.disconnectedSuccess'));
			}
			else if (errorFor(accountID)) setActionError(errorFor(accountID));
		} finally { if (generation === accountViewGeneration) setAccountSessionLoading(false); }
	};
	const toggleAccountSession = async (account: AccurateAccountDTO) => {
		accountViewGeneration++;
		setSelectedAccountID(account.id);
		const connected = effectiveConnected(account);
		setAccountDetailStatus({ enabled: account.enabled, connected, accountId: account.id, accountName: account.name, database: verificationFor(account)?.status?.database ?? account.database });
		if (connected) { await disconnectSelectedAccount(); return; }
		if (canConnect(account)) await connectSelectedAccount();
	};
	const [sources] = createResource(
		() => accountDetailStatus().connected&&auth.hasPermission('accurate:read')?(selectedAccountID()??0):0,
		async(accountID)=>{if(!accountID)return[];try{return await api.getAccurateSources(accountID);}catch(err){if(selectedAccountID()===accountID)setActionError(err instanceof Error?err.message:t('common.unknownError'));return[];}}
	);


	return (
		<Show when={auth.hasPermission('accurate_account:read')} fallback={
			<Show when={auth.hasPermission('accurate:read')} fallback={<Alert variant="destructive"><AlertTitle>{t('common.error')}</AlertTitle><AlertDescription>{t('accurate.accessDenied')}</AlertDescription></Alert>}>
				<Card class="w-full max-w-5xl mx-auto">
					<CardHeader><CardTitle>{t('accurate.activeWorkstationAccount')}</CardTitle><CardDescription>{workstationStatus()?.accountName || t('accurate.noActiveAccount')}</CardDescription></CardHeader>
					<CardContent class="space-y-3">
						<p role="status" aria-live="polite">{workstationLoading() ? t('accurate.sessionChecking') : workstationError() ? t('accurate.sessionCheckFailed') : !workstationStatus()?.accountId ? t('accurate.noActiveAccount') : workstationStatus()?.provider === 'official' ? (workstationStatus()?.connected ? t('accurate.connected') : t('accurate.disconnected')) : verificationLabel(verificationByAccount()[workstationStatus()!.accountId!])}</p>
						<Show when={workstationStatus()?.provider === 'web' && workstationStatus()?.connected}>
							<Button variant="outline" disabled={workstationLoading() || verificationByAccount()[workstationStatus()!.accountId!]?.state === 'checking'} onClick={() => void refreshWorkstation(true)}>{t('accurate.refreshStatus')}</Button>
						</Show>
					</CardContent>
				</Card>
			</Show>
		}>
		<div class="space-y-6 w-full min-w-0 max-w-5xl mx-auto pb-12">
      {/* Page Header */}
      <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4 border-b border-border pb-5">
		<div class="flex items-center gap-3 min-w-0">
          <div class="p-2 rounded-lg bg-primary/10 text-primary">
            <IconCloudComputing class="size-6" />
          </div>
		<div class="min-w-0">
			<h1 class="text-2xl font-bold tracking-tight text-foreground">{t('accurate.accountPageTitle')}</h1>
	<p class="text-sm text-muted-foreground mt-0.5 break-words">{t('accurate.accountPageDescription')}</p>
          </div>
        </div>
		<Show when={auth.hasPermission('accurate_account:create')}>
			<Button onClick={() => openAccountDialog()}>{t('accurate.addAccount')}</Button>
		</Show>
      </div>

      {/* Feedback Alerts */}
      <Show when={actionSuccess()}>
        <div class="flex items-center gap-2 p-3 text-sm rounded-lg bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border border-emerald-500/20">
          <IconCheck class="h-4 w-4 shrink-0" />
          <span>{actionSuccess()}</span>
        </div>
      </Show>

	<Show when={actionError()}>
        {(err) => (
          <Alert variant="destructive">
            <IconAlertCircle class="size-4" />
            <AlertTitle>{t('common.error')}</AlertTitle>
            <AlertDescription class="text-xs">{err()}</AlertDescription>
          </Alert>
        )}
      </Show>

		<Show when={auth.hasPermission('accurate_account:read')}>
			<Card class="border-border shadow-sm">
				<CardHeader>
					<CardTitle>{t('accurate.accountList')}</CardTitle>
					<CardDescription>{t('accurate.activeWorkstationAccount')}: {accountsResource()?.find((account) => account.is_default)?.name || t('accurate.noDatabaseSelected')}</CardDescription>
				</CardHeader>
				<CardContent class="p-0">
					<Show when={!accountsResource.loading} fallback={<div class="p-6"><TableSkeleton columns={5} rows={3} /></div>}>
						<Show when={(accountsResource() || []).length > 0} fallback={<p class="p-6 text-sm text-muted-foreground">{t('accurate.noStoredAccounts')}</p>}>
							<div class="space-y-3 p-3 sm:hidden">
								<For each={accountsResource()}>{(account) => <div class="rounded-md border border-border p-3 space-y-3">
									<div><button type="button" class="font-medium underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={() => void inspectAccount(account.id)}>{account.name}</button><div class="text-xs text-muted-foreground break-all">{account.email}</div></div>
									<div class="flex flex-wrap items-center gap-2"><Badge variant="outline">{account.provider === 'web' ? t('accurate.providerWeb') : t('accurate.providerOfficial')}</Badge><Badge variant={account.enabled ? 'default' : 'secondary'}>{account.enabled ? t('accurate.enabled') : t('accurate.disabled')}</Badge><Show when={account.is_default}><Badge variant="outline">{t('accurate.activeWorkstationAccount')}</Badge></Show></div>
									<p class="text-sm text-muted-foreground" role="status" aria-live="polite">{statusLabel(account)}{verificationFor(account)?.status?.verificationError ? ` — ${verificationFor(account)?.status?.verificationError}` : null}{hasDatabaseSession(account) && (verificationFor(account)?.status?.database?.alias || account.database?.alias) ? ` · ${verificationFor(account)?.status?.database?.alias || account.database?.alias}` : null}</p>
									<Show when={account.provider === 'web' && (verificationFor(account)?.state === 'failed' || verificationFor(account)?.status?.sessionState === 'unverified')}><Button variant="outline" size="sm" onClick={() => void verifyAccount(account.id)}>{t('accurate.refreshStatus')}</Button></Show>
									<div class="flex flex-wrap gap-2"><Show when={auth.hasPermission(effectiveConnected(account) ? 'accurate:delete' : 'accurate:create') && (effectiveConnected(account) || canConnect(account))}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={effectiveConnected(account) ? t('accurate.disconnectBtn') : t('accurate.connectBtn')} disabled={!account.enabled || accountSessionLoading()} onClick={() => void toggleAccountSession(account)}><Show when={accountSessionLoading() && selectedAccountID() === account.id && connectDialogAccountID() == null} fallback={<Show when={effectiveConnected(account)} fallback={<IconPlugConnected class="size-4" />}><IconPlugConnectedX class="size-4" /></Show>}><IconLoader2 class="size-4 animate-spin" /></Show></TooltipTrigger><TooltipContent>{effectiveConnected(account) ? t('accurate.disconnectBtn') : t('accurate.connectBtn')}</TooltipContent></Tooltip></Show><Show when={account.enabled && hasDatabaseSession(account) && auth.hasPermission('accurate:update')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={t('accurate.switchDatabase')} disabled={accountSessionLoading()} onClick={() => void openDatabaseSwitcher(account)}><IconDatabase class="size-4" /></TooltipTrigger><TooltipContent>{t('accurate.switchDatabase')}</TooltipContent></Tooltip></Show><Show when={auth.hasPermission('accurate_account:update')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={t('common.edit')} onClick={() => openAccountDialog(account)}><IconPencil class="size-4" /></TooltipTrigger><TooltipContent>{t('common.edit')}</TooltipContent></Tooltip><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={t('accurate.useAccount')} disabled={!account.enabled || !account.connected || account.is_default || accountMutationID() === account.id || accountSessionLoading()} onClick={() => void activateAccount(account)}><IconCheck class="size-4" /></TooltipTrigger><TooltipContent>{t('accurate.useAccount')}</TooltipContent></Tooltip></Show><Show when={auth.hasPermission('accurate_account:delete')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="destructive" aria-label={t('accurate.deleteAccount')} onClick={() => setDeletingAccount(account)}><IconTrash class="size-4" /></TooltipTrigger><TooltipContent>{t('accurate.deleteAccount')}</TooltipContent></Tooltip></Show></div>
								</div>}</For>
							</div>
							<div class="hidden sm:block">
							<DataTable>
								<TableHeader><TableRow><TableHead>{t('accurate.accountName')}</TableHead><TableHead>{t('accurate.provider')}</TableHead><TableHead>{t('common.status')}</TableHead><TableHead>{t('accurate.activeDatabase')}</TableHead><TableHead class="text-right">{t('userManagement.actions')}</TableHead></TableRow></TableHeader>
								<TableBody>
									<For each={accountsResource()}>{(account) => <TableRow>
						<TableCell><button type="button" class="text-left font-medium underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" onClick={() => void inspectAccount(account.id)}>{account.name}</button><div class="text-xs text-muted-foreground">{account.email}</div></TableCell>
										<TableCell>{account.provider === 'web' ? t('accurate.providerWeb') : t('accurate.providerOfficial')}</TableCell>
										<TableCell><Badge variant={account.enabled ? 'default' : 'secondary'}>{account.enabled ? t('accurate.enabled') : t('accurate.disabled')}</Badge></TableCell>
										<TableCell><span role="status" aria-live="polite">{statusLabel(account)}</span>{verificationFor(account)?.status?.verificationError ? ` — ${verificationFor(account)?.status?.verificationError}` : null}{hasDatabaseSession(account) ? ` · ${verificationFor(account)?.status?.database?.alias || account.database?.alias || t('accurate.connected')}` : null}{account.is_default && <Badge class="ml-2" variant="outline">{t('accurate.activeWorkstationAccount')}</Badge>}<Show when={account.provider === 'web' && (verificationFor(account)?.state === 'failed' || verificationFor(account)?.status?.sessionState === 'unverified')}><Button variant="outline" size="sm" onClick={() => void verifyAccount(account.id)}>{t('accurate.refreshStatus')}</Button></Show></TableCell>
										<TableCell class="text-right"><div class="flex justify-end gap-2">
											<Show when={auth.hasPermission(effectiveConnected(account) ? 'accurate:delete' : 'accurate:create') && (effectiveConnected(account) || canConnect(account))}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={effectiveConnected(account) ? t('accurate.disconnectBtn') : t('accurate.connectBtn')} disabled={!account.enabled || accountSessionLoading()} onClick={() => void toggleAccountSession(account)}><Show when={accountSessionLoading() && selectedAccountID() === account.id && connectDialogAccountID() == null} fallback={<Show when={effectiveConnected(account)} fallback={<IconPlugConnected class="size-4" />}><IconPlugConnectedX class="size-4" /></Show>}><IconLoader2 class="size-4 animate-spin" /></Show></TooltipTrigger><TooltipContent>{effectiveConnected(account) ? t('accurate.disconnectBtn') : t('accurate.connectBtn')}</TooltipContent></Tooltip></Show>
											<Show when={account.enabled && hasDatabaseSession(account) && auth.hasPermission('accurate:update')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={t('accurate.switchDatabase')} disabled={accountSessionLoading()} onClick={() => void openDatabaseSwitcher(account)}><IconDatabase class="size-4" /></TooltipTrigger><TooltipContent>{t('accurate.switchDatabase')}</TooltipContent></Tooltip></Show>
											<Show when={auth.hasPermission('accurate_account:update')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={t('common.edit')} onClick={() => openAccountDialog(account)}><IconPencil class="size-4" /></TooltipTrigger><TooltipContent>{t('common.edit')}</TooltipContent></Tooltip></Show>
											<Show when={auth.hasPermission('accurate_account:update')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="outline" aria-label={t('accurate.useAccount')} disabled={!account.enabled || !account.connected || account.is_default || accountMutationID() === account.id || accountSessionLoading()} onClick={() => void activateAccount(account)}><IconCheck class="size-4" /></TooltipTrigger><TooltipContent>{t('accurate.useAccount')}</TooltipContent></Tooltip></Show>
											<Show when={auth.hasPermission('accurate_account:delete')}><Tooltip><TooltipTrigger as={Button} size="icon" variant="destructive" aria-label={t('accurate.deleteAccount')} onClick={() => setDeletingAccount(account)}><IconTrash class="size-4" /></TooltipTrigger><TooltipContent>{t('accurate.deleteAccount')}</TooltipContent></Tooltip></Show>
										</div></TableCell>
									</TableRow>}</For>
								</TableBody>
							</DataTable>
			</div>
						</Show>
					</Show>
				</CardContent>
			</Card>
		</Show>

		<Dialog open={accountDialogOpen()} onOpenChange={setAccountDialogOpen}>
			<DialogContent class="sm:max-w-lg">
				<form onSubmit={saveAccount} class="space-y-4">
					<DialogHeader><DialogTitle>{editingAccount() ? t('common.edit') : t('accurate.addAccount')}</DialogTitle><DialogDescription>{t('accurate.configuredLeaveBlank')}</DialogDescription></DialogHeader>
					<label class="grid gap-1 text-sm">{t('accurate.accountName')}<input required value={accountName()} onInput={(e) => setAccountName(e.currentTarget.value)} class="h-9 rounded-md border border-input bg-background px-3" /></label>
					<Show when={!editingAccount()}><label class="grid gap-1 text-sm">{t('accurate.provider')}<select value={accountProvider()} onChange={(e) => setAccountProvider(e.currentTarget.value as 'web' | 'official')} class="h-9 rounded-md border border-input bg-background px-3"><option value="web">{t('accurate.providerWeb')}</option><option value="official">{t('accurate.providerOfficial')}</option></select></label></Show>
					<label class="flex items-center gap-2 text-sm"><input type="checkbox" checked={accountEnabled()} onChange={(e) => setAccountEnabled(e.currentTarget.checked)} />{t('accurate.enabled')}</label>
					<Show when={accountProvider() === 'web'}><label class="grid gap-1 text-sm">{t('accurate.accountEmail')}<input required type="email" value={accountEmail()} onInput={(e) => setAccountEmail(e.currentTarget.value)} class="h-9 rounded-md border border-input bg-background px-3" /></label><label class="grid gap-1 text-sm">{t('accurate.password')}<input type="password" required={!editingAccount()} value={accountPassword()} onInput={(e) => setAccountPassword(e.currentTarget.value)} class="h-9 rounded-md border border-input bg-background px-3" /></label><Show when={editingAccount()?.has_password}><p class="text-xs text-muted-foreground">{t('accurate.configuredLeaveBlank')}</p></Show></Show>
					<Show when={accountProvider() === 'official'}><label class="grid gap-1 text-sm">API token<input type="password" required={!editingAccount()} value={accountToken()} onInput={(e) => setAccountToken(e.currentTarget.value)} class="h-9 rounded-md border border-input bg-background px-3" /></label><Show when={editingAccount()?.has_api_token}><p class="text-xs text-muted-foreground">{t('accurate.configuredLeaveBlank')}</p></Show></Show>
					<label class="grid gap-1 text-sm">{t('accurate.signatureSecret')}<input type="password" value={accountSignature()} onInput={(e) => setAccountSignature(e.currentTarget.value)} class="h-9 rounded-md border border-input bg-background px-3" /></label>
					<Show when={editingAccount()?.has_signature_secret}><label class="flex items-center gap-2 text-sm"><input type="checkbox" checked={clearSignature()} onChange={(e) => setClearSignature(e.currentTarget.checked)} />{t('accurate.clearSignatureSecret')}</label></Show>
					<DialogFooter><Button type="button" variant="outline" onClick={() => setAccountDialogOpen(false)}>{t('common.cancel')}</Button><Button type="submit" disabled={savingAccount()}>{savingAccount() ? t('common.loading') : t('common.save')}</Button></DialogFooter>
				</form>
			</DialogContent>
		</Dialog>

		<AlertDialog open={!!deletingAccount()} onOpenChange={(open) => !open && setDeletingAccount(null)}>
			<AlertDialogContent><AlertDialogTitle>{t('accurate.deleteAccount')}</AlertDialogTitle><AlertDialogDescription>{t('accurate.deleteAccountWarning', { name: deletingAccount()?.name || '' })}</AlertDialogDescription><AlertDialogFooter><Button variant="outline" onClick={() => setDeletingAccount(null)}>{t('common.cancel')}</Button><Button variant="destructive" disabled={accountMutationID() !== null} onClick={() => void confirmDeleteAccount()}>{t('accurate.deleteAccount')}</Button></AlertDialogFooter></AlertDialogContent>
		</AlertDialog>

		<Dialog open={connectDialogAccountID() !== null} onOpenChange={(open) => { if (!open) closeConnectDialog(); }}>
			<DialogContent class="sm:max-w-md">
				<DialogHeader>
					<DialogTitle class="flex items-center gap-2 text-base">
						<Show when={connectDialogChallengeID()} fallback={<IconDatabase class="size-5 text-primary" />}>
							<IconKey class="size-5 text-amber-500" />
						</Show>
						<span>
							{connectDialogChallengeID()
								? t('accurate.totpTitle')
								: connectDialogMode() === 'switch'
								? t('accurate.switchDatabase')
								: t('accurate.selectDatabase')}
						</span>
					</DialogTitle>
					<DialogDescription>
						{connectDialogChallengeID()
							? t('accurate.totpDesc')
							: connectDialogMode() === 'switch'
							? t('accurate.selectDatabaseDesc')
							: t('accurate.selectDatabasePrompt')}
					</DialogDescription>
					<Show when={connectDialogAccount()}>
						{(account) => (
							<p class="mt-1 text-xs text-muted-foreground">
								{account().name}{account().email ? ` · ${account().email}` : ''}
							</p>
						)}
					</Show>
				</DialogHeader>

				<Show when={connectDialogError()}>
					{(err) => (
						<Alert variant="destructive">
							<IconAlertCircle class="size-4" />
							<AlertTitle>{t('common.error')}</AlertTitle>
							<AlertDescription class="text-xs">{err()}</AlertDescription>
						</Alert>
					)}
				</Show>

				<Show
					when={connectDialogChallengeID()}
					fallback={
						<div class="space-y-3 py-2">
							<Show
								when={!accountSessionLoading() || connectDialogDatabases().length > 0}
								fallback={
									<div class="flex items-center justify-center gap-2 py-6 text-sm text-muted-foreground">
										<IconLoader2 class="size-4 animate-spin" />
										<span>{t('accurate.loadingDatabases')}</span>
									</div>
								}
							>
								<Show
									when={connectDialogDatabases().length > 0}
									fallback={<p class="py-4 text-center text-sm text-muted-foreground">{t('accurate.noDatabases')}</p>}
								>
									<div class="max-h-64 overflow-y-auto space-y-2 pr-1">
										<For each={connectDialogDatabases()}>
											{(db) => {
												const currentDBID = () => {
													const acc = connectDialogAccount();
													if (!acc) return undefined;
													return verificationFor(acc)?.status?.database?.id ?? statusFor(acc.id).database?.id ?? acc.database?.id;
												};
												const isCurrent = () => connectDialogMode() === 'switch' && currentDBID() === db.id;
												const isSelectingThis = () => accountSessionLoading() && selectingDatabaseID() === db.id;
												return (
													<button
														type="button"
														disabled={accountSessionLoading() || isCurrent()}
														onClick={() => {
															const id = connectDialogAccountID();
															if (id != null) void selectDatabaseForAccount(id, db.id);
														}}
														class={`w-full text-left p-3 rounded-lg border transition-colors flex items-center justify-between gap-3 group ${
															isCurrent()
																? 'bg-primary/10 border-primary'
																: 'bg-card hover:bg-accent hover:text-accent-foreground disabled:opacity-60'
														}`}
													>
														<div class="min-w-0">
															<div class="font-medium text-xs text-foreground flex items-center gap-2">
																<span class="truncate">{db.alias || t('barcode.databaseFallback', { id: db.id })}</span>
																<Show when={isCurrent()}>
																	<Badge variant="outline" class="text-[10px] shrink-0">{t('accurate.currentDatabase')}</Badge>
																</Show>
															</div>
															<div class="text-[10px] text-muted-foreground truncate mt-0.5">
																ID: {db.id}{db.host ? ` • ${db.host}` : ''}
															</div>
														</div>
														<Show
															when={isSelectingThis()}
															fallback={<IconDatabase class="size-4 shrink-0 text-muted-foreground group-hover:text-primary transition-colors" />}
														>
															<IconLoader2 class="size-4 shrink-0 animate-spin text-primary" />
														</Show>
													</button>
												);
											}}
										</For>
									</div>
								</Show>
							</Show>
							<DialogFooter class="sm:justify-end pt-2">
								<Button type="button" variant="outline" disabled={accountSessionLoading()} onClick={closeConnectDialog}>
									{t('common.cancel')}
								</Button>
							</DialogFooter>
						</div>
					}
				>
					<form
						onSubmit={(e) => {
							e.preventDefault();
							void connectSelectedAccount();
						}}
						class="space-y-4 py-2"
					>
						<div class="space-y-2">
							<label class="text-xs font-semibold text-foreground">{t('accurate.totpTitle')}</label>
							<input
								type="text"
								inputmode="numeric"
								autocomplete="one-time-code"
								required
								maxLength={6}
								value={otp()}
								onInput={(e) => setOtp(e.currentTarget.value)}
								placeholder={t('accurate.totpPlaceholder')}
								class="w-full text-center font-mono text-lg tracking-widest px-3 py-2 border rounded-md bg-background focus:outline-none focus:ring-2 focus:ring-primary"
							/>
						</div>
						<DialogFooter class="sm:justify-end gap-2 pt-2">
							<Button type="button" variant="outline" disabled={accountSessionLoading()} onClick={closeConnectDialog}>
								{t('common.cancel')}
							</Button>
							<Button type="submit" disabled={accountSessionLoading() || otp().trim().length < 6}>
								<Show when={accountSessionLoading()}>
									<IconLoader2 class="mr-2 size-4 animate-spin" />
								</Show>
								{accountSessionLoading() ? t('accurate.verifying') : t('accurate.verifyContinue')}
							</Button>
						</DialogFooter>
					</form>
				</Show>
			</DialogContent>
		</Dialog>



		<Show when={accountDetailStatus().connected}>
        {/* Section 4: Document Sources Card (visible when connected + accurate:read) */}
        <PermissionGuard permission="accurate:read">
          <Card class="border-border shadow-sm">
            <CardHeader class="pb-3 border-b border-border/60">
              <CardTitle class="text-base font-semibold flex items-center gap-2">
                <IconFileText class="size-4 text-primary" />
                <span>{t('accurate.documentSources')}</span>
              </CardTitle>
              <CardDescription class="text-xs">
                {selectedAccount()
                  ? `${selectedAccount()!.name}${accountDetailStatus().database?.alias ? ` · ${accountDetailStatus().database?.alias}` : ''} — ${t('accurate.documentSourcesDesc')}`
                  : t('accurate.documentSourcesDesc')}
              </CardDescription>
            </CardHeader>
            <CardContent class="p-0">
              <DataTable>
                <TableHeader>
                  <TableRow class="hover:bg-transparent">
                    <TableHead>{t('accurate.sourceName')}</TableHead>
                    <TableHead class="w-[180px]">{t('accurate.sourceDataPlan')}</TableHead>
                    <TableHead class="w-[160px] text-right">{t('common.status')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <Show
                    when={!sources.loading}
                    fallback={<TableSkeleton columns={3} rows={4} />}
                  >
                    <Show
                      when={(sources() || []).length > 0}
                      fallback={
                        <TableRow>
                          <TableCell
                            colSpan={3}
                            class="h-24 text-center text-sm text-muted-foreground"
                          >
                            {t('accurate.noSources')}
                          </TableCell>
                        </TableRow>
                      }
                    >
                      <For each={sources()}>
                        {(src) => (
                          <TableRow>
                            <TableCell>
                              <div class="font-medium text-sm text-foreground">{src.name}</div>
                              <div class="text-[11px] font-mono text-muted-foreground">{src.id}</div>
                            </TableCell>
                            <TableCell>
                              <Badge variant="outline" class="font-mono text-xs">
                                {src.dataPlan}
                              </Badge>
                            </TableCell>
                            <TableCell class="text-right">
                              <Show
                                when={src.available}
                                fallback={
                                  <Tooltip>
                                    <TooltipTrigger
                                      as="span"
                                      class="inline-flex cursor-help"
                                      aria-label={src.reason || t('accurate.noReasonProvided')}
                                    >
                                      <Badge
                                        variant="outline"
                                        class="gap-1 text-xs bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/20"
                                      >
                                        <span>{t('accurate.sourceUnavailable')}</span>
                                        <IconInfoCircle class="size-3.5" />
                                      </Badge>
                                    </TooltipTrigger>
                                    <TooltipContent class="max-w-xs text-xs">
                                      <div class="font-semibold mb-0.5">
                                        {t('accurate.sourceReason')}
                                      </div>
                                      <div>{src.reason || t('accurate.noReasonProvided')}</div>
                                    </TooltipContent>
                                  </Tooltip>
                                }
                              >
                                <Badge
                                  variant="outline"
                                  class="text-xs bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/20"
                                >
                                  {t('accurate.sourceAvailable')}
                                </Badge>
                              </Show>
                            </TableCell>
                          </TableRow>
                        )}
                      </For>
                    </Show>
                  </Show>
                </TableBody>
              </DataTable>
            </CardContent>
          </Card>
        </PermissionGuard>
      </Show>

		</div>
		</Show>
	);
};

export default AccurateAccount;
