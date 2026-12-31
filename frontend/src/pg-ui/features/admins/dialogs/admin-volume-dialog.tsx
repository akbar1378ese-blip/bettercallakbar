import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { Minus, Plus } from 'lucide-react';

import { Button } from '@/pg-ui/components/ui/button';
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/pg-ui/components/ui/dialog';
import { DecimalInput } from '@/pg-ui/components/common/decimal-input';
import { cn } from '@/pg-ui/lib/utils';
import { useAdjustAdminDataLimit, type AdminDetails } from '@/pg-ui/service/api';
import { formatBytes } from '@/pg-ui/utils/formatByte';

interface AdminVolumeDialogProps {
  admin: AdminDetails | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

const BYTES_PER_GIGABYTE = 1024 * 1024 * 1024;

export default function AdminVolumeDialog({ admin, open, onOpenChange }: AdminVolumeDialogProps) {
  const { t } = useTranslation();
  const mutation = useAdjustAdminDataLimit();
  const [mode, setMode] = useState<'add' | 'subtract'>('add');
  const [amount, setAmount] = useState<number | undefined>(undefined);

  useEffect(() => {
    if (open) {
      setMode('add');
      setAmount(undefined);
    }
  }, [open, admin?.id]);

  const dataLimit = admin?.data_limit ?? 0;
  const unlimited = dataLimit <= 0;
  const validAmount = typeof amount === 'number' && Number.isFinite(amount) && amount > 0 ? amount : 0;
  const amountBytes = Math.round(validAmount * BYTES_PER_GIGABYTE);
  const deltaBytes = mode === 'add' ? amountBytes : -amountBytes;
  const nextLimit = dataLimit + deltaBytes;
  const exceedsZero = mode === 'subtract' && amountBytes > 0 && nextLimit <= 0;
  const canSubmit = !unlimited && amountBytes > 0 && nextLimit > 0 && !mutation.isPending;

  async function handleSubmit() {
    if (!admin || !canSubmit) return;
    try {
      const updated = await mutation.mutateAsync({ adminId: admin.id, deltaBytes });
      toast.success(t('admins.adjustVolumeSuccess', {
        name: admin.username,
        defaultValue: 'Volume updated for {name}',
      }), {
        description: t('admins.adjustVolumeNewQuota', {
          value: formatBytes(updated.data_limit ?? nextLimit),
          defaultValue: 'New quota: {value}',
        }),
      });
      onOpenChange(false);
    } catch (error) {
      const message = error instanceof Error && error.message
        ? error.message
        : t('admins.adjustVolumeFailed', { name: admin.username, defaultValue: 'Failed to update volume for {name}' });
      toast.error(t('error', { defaultValue: 'Error' }), { description: message });
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>
            {t('admins.adjustVolumeTitle', { name: admin?.username || '', defaultValue: 'Adjust volume for {name}' })}
          </DialogTitle>
          <DialogDescription>
            {t('admins.adjustVolumeDesc', { defaultValue: 'Add or subtract volume from this admin quota.' })}
          </DialogDescription>
        </DialogHeader>

        <div className="flex flex-col gap-4">
          <div className="grid grid-cols-3 gap-2 rounded-md border p-3 text-xs">
            <div className="flex flex-col gap-1">
              <span className="text-muted-foreground">{t('admins.adjustVolumeCurrent', { defaultValue: 'Current quota' })}</span>
              <span dir="ltr" className="font-medium">{unlimited ? '∞' : formatBytes(dataLimit)}</span>
            </div>
            <div className="flex flex-col gap-1">
              <span className="text-muted-foreground">{t('admins.used.traffic', { defaultValue: 'Used traffic' })}</span>
              <span dir="ltr" className="font-medium">{formatBytes(admin?.used_traffic ?? 0)}</span>
            </div>
            <div className="flex flex-col gap-1">
              <span className="text-muted-foreground">{t('admins.remainingPool', { defaultValue: 'Remaining allocatable' })}</span>
              <span dir="ltr" className="font-medium">{unlimited ? '∞' : formatBytes(admin?.remaining_bytes ?? 0)}</span>
            </div>
          </div>

          {unlimited ? (
            <p className="text-muted-foreground text-sm">
              {t('admins.adjustVolumeUnlimited', { defaultValue: 'This admin has unlimited quota. Set a data limit first.' })}
            </p>
          ) : (
            <>
              <div className="grid grid-cols-2 gap-2">
                <Button
                  type="button"
                  variant={mode === 'add' ? 'default' : 'outline'}
                  onClick={() => setMode('add')}
                >
                  <Plus className="mr-1 h-4 w-4" />
                  {t('admins.adjustVolumeAdd', { defaultValue: 'Add' })}
                </Button>
                <Button
                  type="button"
                  variant={mode === 'subtract' ? 'default' : 'outline'}
                  onClick={() => setMode('subtract')}
                >
                  <Minus className="mr-1 h-4 w-4" />
                  {t('admins.adjustVolumeSubtract', { defaultValue: 'Subtract' })}
                </Button>
              </div>

              <div className="flex flex-col gap-1.5">
                <label htmlFor="admin-volume-gb" className="text-sm font-medium">
                  {t('admins.adjustVolumeAmount', { defaultValue: 'Volume (GB)' })}
                </label>
                <DecimalInput
                  id="admin-volume-gb"
                  value={amount ?? null}
                  onValueChange={value => setAmount(value)}
                  minimumValue={0}
                  placeholder="10"
                  autoFocus
                />
                {exceedsZero && (
                  <span className="text-destructive text-xs">
                    {t('admins.adjustVolumeBelowZero', { defaultValue: 'Subtracted volume cannot make the quota zero or negative.' })}
                  </span>
                )}
                {amountBytes > 0 && nextLimit > 0 && (
                  <span className={cn('text-muted-foreground text-xs')}>
                    {t('admins.adjustVolumePreview', {
                      from: formatBytes(dataLimit),
                      to: formatBytes(nextLimit),
                      defaultValue: '{from} → {to}',
                    })}
                  </span>
                )}
              </div>
            </>
          )}
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={mutation.isPending}>
            {t('cancel', { defaultValue: 'Cancel' })}
          </Button>
          <Button type="button" onClick={() => void handleSubmit()} disabled={!canSubmit}>
            {mutation.isPending
              ? t('loading', { defaultValue: 'Loading' })
              : t('confirm', { defaultValue: 'Confirm' })}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
