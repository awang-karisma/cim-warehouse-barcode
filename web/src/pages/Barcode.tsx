import { type Component, For, Show } from 'solid-js';
import { A, useSearchParams } from '@solidjs/router';
import { AccurateLoginModal } from '~/components/barcode/AccurateLoginModal';
import { ItemSearchDrawer } from '~/components/barcode/ItemSearchDrawer';
import { TransactionDrawer } from '~/components/barcode/TransactionDrawer';
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from '~/components/ui/alert-dialog';
import { Button } from '~/components/ui/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '~/components/ui/dropdown-menu';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '~/components/ui/tabs';
import { useI18n } from '~/i18n';
import { canOpenLabelPrintPage, useAuth } from '~/auth';
import { LabelPrintRouteGuard } from '~/components/barcode/LabelPrintRouteGuard';
import { LABEL_PRINT_LINKS } from '~/components/barcode/labelPrintLinks';
import {
  designToDelete,
  handleConfirmDelete,
  isDeletingDesign,
  setDesignToDelete,
} from '~/stores/presetDraft';
import {
  IconFileInvoice,
  IconLayout2,
  IconPrinter,
  IconScan,
  IconTemplate,
} from '@tabler/icons-solidjs';
import {
  isSearchOpen,
  isTransactionOpen,
  setIsSearchOpen,
  setIsTransactionOpen,
} from './barcode/drawerState';
import { PresetsTab } from './barcode/PresetsTab';
import { PreviewTab } from './barcode/PreviewTab';
import { QueueTab } from './barcode/QueueTab';

import { DesignerTab } from './barcode/DesignerTab';
const VALID_TABS = ['queue', 'designer', 'presets', 'preview'] as const;
type TabKey = (typeof VALID_TABS)[number];

export const Barcode: Component = () => (
  <LabelPrintRouteGuard page="manual">
    <BarcodeWorkspace />
  </LabelPrintRouteGuard>
);

const BarcodeWorkspace: Component = () => {
  const { t } = useI18n();
  const [search, setSearch] = useSearchParams<{ tab?: string }>();
  const auth = useAuth();
  const allowedTransactionLinks = () => LABEL_PRINT_LINKS.filter(
    (link) => link.page !== 'manual' && canOpenLabelPrintPage(auth.hasPermission, link.page)
  );

  const activeTab = (): TabKey => {
    const tab = search.tab;
    if (tab && (VALID_TABS as readonly string[]).includes(tab)) {
      return tab as TabKey;
    }
    return 'queue';
  };

  const handleTabChange = (value: string) => {
    const nextTab = (VALID_TABS as readonly string[]).includes(value) ? value : 'queue';
    setSearch({ tab: nextTab });
  };

  return (
    <div class="barcode-print-root space-y-6">
      <Tabs value={activeTab()} onChange={handleTabChange} class="space-y-6">
        <div class="no-print flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <TabsList class="no-print w-full grid grid-cols-2 sm:w-auto sm:inline-flex h-auto sm:h-9 p-1 gap-1 sm:gap-0">
            <TabsTrigger value="queue" class="gap-2 text-xs sm:text-sm h-8 sm:h-7 px-3">
              <IconScan class="size-4 shrink-0" />
              <span>{t('barcode.queueTab')}</span>
            </TabsTrigger>
            <TabsTrigger value="designer" class="gap-2 text-xs sm:text-sm h-8 sm:h-7 px-3">
              <IconLayout2 class="size-4 shrink-0" />
              <span>{t('barcode.designerTab')}</span>
            </TabsTrigger>
            <TabsTrigger value="presets" class="gap-2 text-xs sm:text-sm h-8 sm:h-7 px-3">
              <IconTemplate class="size-4 shrink-0" />
              <span>{t('barcode.presetsTab')}</span>
            </TabsTrigger>
            <TabsTrigger value="preview" class="gap-2 text-xs sm:text-sm h-8 sm:h-7 px-3">
              <IconPrinter class="size-4 shrink-0" />
              <span>{t('barcode.previewTab')}</span>
            </TabsTrigger>
          </TabsList>

          <Show when={allowedTransactionLinks().length > 0}>
            <DropdownMenu>
              <DropdownMenuTrigger as={Button} variant="outline" size="sm" class="no-print h-9 gap-1.5 self-start sm:self-auto text-xs">
                <IconFileInvoice class="size-4 shrink-0" />
                <span>{t('nav.orderItems')}</span>
              </DropdownMenuTrigger>
              <DropdownMenuContent>
                <For each={allowedTransactionLinks()}>
                  {(link) => (
                    <DropdownMenuItem as={A} href={link.href} class="gap-2">
                      <link.icon class="size-4" />
                      <span>{t(link.labelKey)}</span>
                    </DropdownMenuItem>
                  )}
                </For>
              </DropdownMenuContent>
            </DropdownMenu>
          </Show>
        </div>

        <TabsContent value="queue">
          <QueueTab />
        </TabsContent>

        <TabsContent value="designer">
          <DesignerTab onGoToPresets={() => handleTabChange('presets')} />
        </TabsContent>

        <TabsContent value="presets">
          <PresetsTab />
        </TabsContent>

        <TabsContent value="preview">
          <PreviewTab />
        </TabsContent>
      </Tabs>

      <AccurateLoginModal />
      <ItemSearchDrawer isOpen={isSearchOpen()} onClose={() => setIsSearchOpen(false)} />

      <Show when={isTransactionOpen() && allowedTransactionLinks().length > 0}>
        <TransactionDrawer isOpen={isTransactionOpen()} onClose={() => setIsTransactionOpen(false)} />
      </Show>
      <AlertDialog
        open={!!designToDelete()}
        onOpenChange={(open) => {
          if (!open) setDesignToDelete(null);
        }}
      >
        <AlertDialogContent>
          <AlertDialogTitle>{t('barcode.deleteDialogTitle')}</AlertDialogTitle>
          <AlertDialogDescription>
            {t('barcode.deleteDialogDesc', { name: designToDelete()?.name ?? '' })}
          </AlertDialogDescription>
          <div class="flex flex-col sm:flex-row sm:justify-end gap-2 mt-4">
            <Button
              variant="outline"
              size="sm"
              disabled={isDeletingDesign()}
              onClick={() => setDesignToDelete(null)}
            >
              {t('common.cancel')}
            </Button>
            <Button
              variant="destructive"
              size="sm"
              disabled={isDeletingDesign()}
              onClick={handleConfirmDelete}
            >
              {isDeletingDesign() ? t('common.deleting') : t('common.delete')}
            </Button>
          </div>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
};
