import { type ParentComponent, Show } from 'solid-js';
import { canOpenLabelPrintPage, useAuth } from '~/auth';
import type { LabelPrintPage } from '~/domain';
import { useI18n } from '~/i18n';
import { Alert, AlertDescription, AlertTitle } from '~/components/ui/alert';

export const LabelPrintRouteGuard: ParentComponent<{ page: LabelPrintPage }> = (props) => {
  const auth = useAuth();
  const { t } = useI18n();

  return (
    <Show
      when={canOpenLabelPrintPage(auth.hasPermission, props.page)}
      fallback={
        <Alert variant="destructive" class="m-6">
          <AlertTitle>{t('labelPrinting.accessDeniedTitle')}</AlertTitle>
          <AlertDescription>{t('labelPrinting.accessDenied')}</AlertDescription>
        </Alert>
      }
    >
      {props.children}
    </Show>
  );
};
