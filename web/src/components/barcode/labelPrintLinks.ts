import {
  IconBarcode,
  IconClipboardCheck,
  IconClipboardList,
  IconFileInvoice,
  IconPackageImport,
  IconShoppingCart,
  IconTruckDelivery,
} from '@tabler/icons-solidjs';
import { ACCURATE_SOURCE, type LabelPrintPage } from '~/domain';
import { ROUTES } from '~/routes';

export const LABEL_PRINT_LINKS = [
  { page: 'manual', href: ROUTES.barcode, labelKey: 'nav.barcodePrinter', icon: IconBarcode },
  { page: ACCURATE_SOURCE.PURCHASE_ORDER, href: ROUTES.purchaseOrders, labelKey: 'nav.purchaseOrders', icon: IconFileInvoice },
  { page: ACCURATE_SOURCE.RECEIVE_ITEM, href: ROUTES.receiveItems, labelKey: 'nav.receiveItems', icon: IconPackageImport },
  { page: ACCURATE_SOURCE.SALES_ORDER, href: ROUTES.salesOrders, labelKey: 'nav.salesOrders', icon: IconShoppingCart },
  { page: ACCURATE_SOURCE.DELIVERY_ORDER, href: ROUTES.deliveryOrders, labelKey: 'nav.deliveryOrders', icon: IconTruckDelivery },
  { page: ACCURATE_SOURCE.STOCK_OPNAME_ORDER, href: ROUTES.stockOpnameOrders, labelKey: 'nav.stockOpnameOrders', icon: IconClipboardList },
  { page: ACCURATE_SOURCE.STOCK_OPNAME_RESULT, href: ROUTES.stockOpnameResults, labelKey: 'nav.stockOpnameResults', icon: IconClipboardCheck },
] as const satisfies readonly { page: LabelPrintPage; href: string; labelKey: string; icon: typeof IconBarcode }[];
