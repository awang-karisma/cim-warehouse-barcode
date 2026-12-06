import { ROUTES } from './routes';

import { ColorModeProvider, ColorModeScript, createLocalStorageManager } from '@kobalte/core';
import { Navigate, Route, Router } from '@solidjs/router';
import { type Component, lazy } from 'solid-js';
import { render } from 'solid-js/web';
import './app.css';

import { App } from './App';
import { AuthProvider, canOpenLabelPrintPage, useAuth } from './auth';
import { LABEL_PRINT_LINKS } from './components/barcode/labelPrintLinks';
import { Alert, AlertDescription, AlertTitle } from './components/ui/alert';
import { I18nProvider, useI18n } from './i18n';
import { Barcode } from './pages/Barcode';
import { PurchaseOrders } from './pages/PurchaseOrders';
import { ReceiveItems } from './pages/ReceiveItems';
import { SalesOrders } from './pages/SalesOrders';
import { DeliveryOrders } from './pages/DeliveryOrders';
import { StockOpnameOrders } from './pages/StockOpnameOrders';
import { StockOpnameResults } from './pages/StockOpnameResults';
import { Privacy } from './pages/Privacy';
import { Receiving } from './pages/Receiving';
import { Opname } from './pages/Opname';
import { Terms } from './pages/Terms';
import { UserManagement } from './pages/UserManagement';
import { RoleManagement } from './pages/RoleManagement';
import { RBACTemplate } from './pages/RBACTemplate';

const ConsoleLanding: Component = () => {
  const auth = useAuth();
  const { t } = useI18n();
  const firstLabelPage = () => LABEL_PRINT_LINKS.find((link) => canOpenLabelPrintPage(auth.hasPermission, link.page));
  const fallback = () => [
    [ROUTES.receiving, 'receiving:read'],
    [ROUTES.opname, 'opname:read'],
    [ROUTES.accurate, 'accurate_account:read'],
    [ROUTES.users, 'user:read'],
    [ROUTES.roles, 'role:read'],
  ] as const;
  const target = () => firstLabelPage()?.href ?? fallback().find(([, permission]) => auth.hasPermission(permission))?.[0];

  return target() ? <Navigate href={target()!} /> : <Alert class="m-6"><AlertTitle>{t('routes.console')}</AlertTitle><AlertDescription>{t('routes.noPageAccess')}</AlertDescription></Alert>;
};

const AccurateAccount = lazy(() =>
  import('~/pages/AccurateAccount').then((m) => ({ default: m.AccurateAccount }))
);

const storageManager = createLocalStorageManager('warehouse-barcode-ui-theme');

const root = document.getElementById('root');
if (root) {
  render(
    () => (
      <>
        <ColorModeScript storageType={storageManager.type} storageKey="warehouse-barcode-ui-theme" />
        <ColorModeProvider storageManager={storageManager}>
          <AuthProvider>
            <I18nProvider>
              <Router root={App}>
                <Route path={ROUTES.root} component={ConsoleLanding} />
                <Route path={ROUTES.barcode} component={Barcode} />
                <Route path={ROUTES.purchaseOrders} component={PurchaseOrders} />
                <Route path={ROUTES.receiveItems} component={ReceiveItems} />
                <Route path={ROUTES.salesOrders} component={SalesOrders} />
                <Route path={ROUTES.deliveryOrders} component={DeliveryOrders} />
                <Route path={ROUTES.stockOpnameOrders} component={StockOpnameOrders} />
                <Route path={ROUTES.stockOpnameResults} component={StockOpnameResults} />
                <Route path={ROUTES.accurate} component={AccurateAccount} />
                <Route path={ROUTES.receiving} component={Receiving} />
                <Route path={ROUTES.opname} component={Opname} />
                <Route path={ROUTES.users} component={UserManagement} />
                <Route path={ROUTES.roles} component={RoleManagement} />
                <Route path={ROUTES.rbacTemplate} component={RBACTemplate} />
                <Route path={ROUTES.privacy} component={Privacy} />
                <Route path={ROUTES.terms} component={Terms} />
              </Router>
            </I18nProvider>
          </AuthProvider>
        </ColorModeProvider>
      </>
    ),
    root
  );
}
