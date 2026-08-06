import type { AdminExtension } from '../registry'
import { enMessages, zhMessages } from './messages'
import PlanTargetContribution from './admin/components/PlanTargetContribution.vue'

export const tokenhubAdminExtension: AdminExtension = {
  name: 'tokenhub',
  routes: [
    {
      path: '/admin/organizations',
      name: 'AdminOrganizations',
      component: () => import('./admin/views/OrganizationsView.vue'),
      meta: {
        requiresAuth: true,
        requiresAdmin: true,
        title: 'Organization Management',
        titleKey: 'admin.organizations.title',
        descriptionKey: 'admin.organizations.description',
      },
    },
  ],
  navigation: [
    {
      path: '/admin/organizations',
      labelKey: 'nav.organizations',
      icon: 'globe',
      order: 30,
      hideInSimpleMode: true,
    },
  ],
  messages: {
    en: enMessages,
    zh: zhMessages,
  },
  contributions: [
    { slot: 'admin.payment.plan.fields', component: PlanTargetContribution },
  ],
}
