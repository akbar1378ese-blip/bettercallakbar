import '@/pg-ui/styles/pasarguard.css'
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Plus } from 'lucide-react';
import { useForm } from 'react-hook-form';
import PageHeader from '@/pg-ui/components/layout/page-header'
import { Separator } from '@/pg-ui/components/ui/separator';
import { toast } from 'sonner';
import AdminsTable from '@/pg-ui/features/admins/components/admins-table'
import AdminModal from '@/pg-ui/features/admins/dialogs/admin-modal'
import AdminVolumeDialog from '@/pg-ui/features/admins/dialogs/admin-volume-dialog'
import { adminFormDefaultValues, adminFormSchema, adminPermissionOverridesDefaultValues } from '@/pg-ui/features/admins/forms/admin-form';
import type { AdminFormValuesInput } from '@/pg-ui/features/admins/forms/admin-form';
import { useModifyAdminById, useRemoveAdminById, useResetAdminUsageById } from '@/pg-ui/service/api';
import type { AdminDetails } from '@/pg-ui/service/api'
import AdminsStatistics from '@/pg-ui/features/admins/components/admin-statistics'
import { zodResolver } from '@hookform/resolvers/zod';
import useDynamicErrorHandler from '@/pg-ui/hooks/use-dynamic-errors'
import { removeAdminFromAdminsCache, upsertAdminInAdminsCache } from '@/pg-ui/utils/adminsCache';
import { useQueryClient } from '@tanstack/react-query';
import { useGetRolesSimple } from '@/pg-ui/service/api';
import { useAdmin } from '@/pg-ui/hooks/use-admin';
import { hasPermission } from '@/pg-ui/utils/rbac';

export default function AdminsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { admin: currentAdmin } = useAdmin()
  const canCreateAdmins = hasPermission(currentAdmin, 'admins', 'create')
  const canUpdateAdmins = hasPermission(currentAdmin, 'admins', 'update')
  const [editingAdmin, setEditingAdmin] = useState<Partial<AdminDetails> | null>(null)
  const [isDialogOpen, setIsDialogOpen] = useState(false)
  const [volumeAdmin, setVolumeAdmin] = useState<AdminDetails | null>(null)
  const [isVolumeDialogOpen, setIsVolumeDialogOpen] = useState(false)
  const [adminCounts, setAdminCounts] = useState<{ total: number; active: number; disabled: number; limited: number } | null>(null)
  const form = useForm<AdminFormValuesInput>({
    resolver: zodResolver(adminFormSchema),
    defaultValues: adminFormDefaultValues,
  })

  const removeAdminMutation = useRemoveAdminById()
  const modifyAdminMutation = useModifyAdminById()
  const rolesQuery = useGetRolesSimple({ query: { enabled: canUpdateAdmins } })
  const resetUsageMutation = useResetAdminUsageById()
  const handleError = useDynamicErrorHandler()

  const getAdminId = (admin: AdminDetails) => {
    if (admin.id == null) {
      toast.error(t('error', { defaultValue: 'Error' }), {
        description: t('admins.missingId', {
          name: admin.username,
          defaultValue: 'Admin "{name}" is missing an id in the current response.',
        }),
      })
      return null
    }

    return admin.id
  }

  const isAdminDisabled = (admin: AdminDetails) => (admin.status || (admin.is_disabled ? 'disabled' : 'active')) === 'disabled'

  const handleDelete = async (admin: AdminDetails) => {
    const adminId = getAdminId(admin)
    if (adminId == null) return

    try {
      await removeAdminMutation.mutateAsync({
        adminId,
      })
      toast.success(t('success', { defaultValue: 'Success' }), {
        description: t('admins.deleteSuccess', {
          name: admin.username,
          defaultValue: 'Admin «{{name}}» has been deleted successfully',
        }),
      })
      removeAdminFromAdminsCache(queryClient, adminId)
    } catch (error) {
      handleError({
        error,
        fields: [],
        form,
        contextKey: 'admins',
      })
    }
  }

  const handleToggleStatus = async (admin: AdminDetails) => {
    const adminId = getAdminId(admin)
    if (adminId == null) return

    try {
      const disabled = isAdminDisabled(admin)
      const updatedAdmin = await modifyAdminMutation.mutateAsync({
        adminId,
        data: {
          status: disabled ? 'active' : 'disabled',
          discord_webhook: admin.discord_webhook,
          sub_template: admin.sub_template,
          telegram_id: admin.telegram_id,
          support_url: admin.support_url,
          profile_title: admin.profile_title,
          sub_domain: admin.sub_domain,
          note: admin.note,
        },
      })
      upsertAdminInAdminsCache(queryClient, updatedAdmin, { allowInsert: true })

      toast.success(t('success', { defaultValue: 'Success' }), {
        description: t(disabled ? 'admins.enableSuccess' : 'admins.disableSuccess', {
          name: admin.username,
          defaultValue: `Admin "{name}" has been ${disabled ? 'enabled' : 'disabled'} successfully`,
        }),
      })
    } catch (error: unknown) {
      const err = error as { status?: number; response?: { status?: number; _data?: { detail?: string }; data?: { detail?: string } }; data?: { detail?: string } } | null | undefined
      const status = err?.status ?? err?.response?.status
      const backendDetail = err?.data?.detail ?? err?.response?._data?.detail ?? err?.response?.data?.detail
      const disabled = isAdminDisabled(admin)
      const defaultDescription = t(disabled ? 'admins.enableFailed' : 'admins.disableFailed', {
        name: admin.username,
        defaultValue: `Failed to ${disabled ? 'enable' : 'disable'} admin "{name}"`,
      })

      toast.error(t('error', { defaultValue: 'Error' }), {
        description: status === 403 && typeof backendDetail === 'string' && backendDetail.trim().length > 0 ? backendDetail : defaultDescription,
      })
    }
  }

  const getRoleIdForAdmin = (admin: AdminDetails) => {
    const roleName = admin.role?.name
    if (admin.role?.is_owner || roleName === 'owner') return 1
    if (admin.role?.id != null) return admin.role.id
    const roleId = rolesQuery.data?.roles.find(role => role.name === roleName)?.id
    if (roleId != null) return roleId
    if (roleName === 'administrator') return 2
    return 3
  }

  const handleEdit = (admin: AdminDetails) => {
    if (!canUpdateAdmins) return

    const roleId = getRoleIdForAdmin(admin)
    setEditingAdmin(admin)
    form.reset({
      username: admin.username,
      role_id: roleId,
      status: (admin.status || (admin.is_disabled ? 'disabled' : 'active')) === 'disabled' ? 'disabled' : 'active',
      data_limit: admin.data_limit ?? null,
      is_disabled: admin.status === 'disabled' || admin.is_disabled || undefined,
      discord_webhook: admin.discord_webhook || '',
      sub_template: admin.sub_template || '',
      telegram_id: admin.telegram_id == null || admin.telegram_id === '' ? undefined : Number(admin.telegram_id),
      support_url: admin.support_url || '',
      profile_title: admin.profile_title || '',
      sub_domain: admin.sub_domain || '',
      note: admin.note || '',
      password: undefined,
      permission_overrides: {
        ...adminPermissionOverridesDefaultValues,
        ...(admin.permission_overrides
          ? (() => {
              const { expire_min, expire_max, on_hold_timeout_min, on_hold_timeout_max, ...rest } = admin.permission_overrides
              return {
                ...rest,
                expire_days_min: expire_min == null ? null : Math.round(Number(expire_min) / 86_400),
                expire_days_max: expire_max == null ? null : Math.round(Number(expire_max) / 86_400),
                on_hold_timeout_days_min: on_hold_timeout_min == null ? null : Math.round(Number(on_hold_timeout_min) / 86_400),
                on_hold_timeout_days_max: on_hold_timeout_max == null ? null : Math.round(Number(on_hold_timeout_max) / 86_400),
              }
            })()
          : {}),
      },
      notification_enable: admin.notification_enable || {
        create: false,
        modify: false,
        delete: false,
        status_change: false,
        reset_data_usage: false,
        data_reset_by_next: false,
        subscription_revoked: false,
      },
    })
    setIsDialogOpen(true)
  }

  const openAdjustVolume = (admin: AdminDetails) => {
    setVolumeAdmin(admin)
    setIsVolumeDialogOpen(true)
  }

  const resetUsage = async (admin: AdminDetails) => {
    const adminId = getAdminId(admin)
    if (adminId == null) return

    try {
      const updatedAdmin = await resetUsageMutation.mutateAsync({
        adminId,
      })
      upsertAdminInAdminsCache(queryClient, updatedAdmin, { allowInsert: true })

      toast.success(t('success', { defaultValue: 'Success' }), {
        description: t('admins.resetUsageSuccess', {
          name: admin.username,
          defaultValue: `Admin "{name}" user usage has been reset successfully`,
        }),
      })
    } catch (_error) {
      toast.error(t('error', { defaultValue: 'Error' }), {
        description: t('admins.resetUsageFailed', {
          name: admin.username,
          defaultValue: `Failed to reset admin "{name}" user usage`,
        }),
      })
    }
  }

  return (
    <div className="flex w-full flex-col items-start gap-2">
      <div className="animate-fade-in w-full transform-gpu" style={{ animationDuration: '400ms' }}>
        <PageHeader
          title="admins.title"
          description="admins.description"
          buttonIcon={Plus}
          buttonText={canCreateAdmins ? 'admins.createAdmin' : undefined}
          onButtonClick={
            canCreateAdmins
              ? () => {
                  setEditingAdmin(null)
                  form.reset(adminFormDefaultValues)
                  setIsDialogOpen(true)
                }
              : undefined
          }
        />
        <Separator />
      </div>

      <div className="w-full px-4 pt-2">
        <div className="animate-slide-up transform-gpu" style={{ animationDuration: '500ms', animationDelay: '100ms', animationFillMode: 'both' }}>
          <AdminsStatistics counts={adminCounts} />
        </div>

        <div className="animate-slide-up transform-gpu" style={{ animationDuration: '500ms', animationDelay: '250ms', animationFillMode: 'both' }}>
          <AdminsTable
            onEdit={handleEdit}
            onDelete={handleDelete}
            onToggleStatus={handleToggleStatus}
            onResetUsage={resetUsage}
            onAdjustVolume={openAdjustVolume}
            onTotalAdminsChange={setAdminCounts}
          />
        </div>

        {(canCreateAdmins || canUpdateAdmins) && (
          <AdminModal
            isDialogOpen={isDialogOpen}
            onOpenChange={open => {
              if (open && editingAdmin && !canUpdateAdmins) return
              if (open && !editingAdmin && !canCreateAdmins) return
              if (!open) {
                setEditingAdmin(null)
                form.reset(adminFormDefaultValues)
              }
              setIsDialogOpen(open)
            }}
            form={form}
            editingAdmin={!!editingAdmin}
            editingAdminId={editingAdmin?.id}
          />
        )}

        <AdminVolumeDialog
          admin={volumeAdmin}
          open={isVolumeDialogOpen}
          onOpenChange={open => {
            if (!open) setVolumeAdmin(null)
            setIsVolumeDialogOpen(open)
          }}
        />
      </div>
    </div>
  )
}
