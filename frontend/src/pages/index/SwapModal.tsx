import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, InputNumber, Modal, Space, Spin, Statistic, Typography } from 'antd';

import { HttpUtil, SizeFormatter } from '@/utils';

export interface SwapInfo {
  supported: boolean;
  managed: boolean;
  path: string;
  size: number;
  total: number;
  used: number;
  onFstab: boolean;
}

interface SwapModalProps {
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
}

export default function SwapModal({ open, onClose, onSaved }: SwapModalProps) {
  const { t } = useTranslation();
  const [info, setInfo] = useState<SwapInfo | null>(null);
  const [sizeMB, setSizeMB] = useState<number | null>(0);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [loadError, setLoadError] = useState('');

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    setLoading(true);
    setLoadError('');
    HttpUtil.get<SwapInfo>('/panel/api/server/swapStatus', undefined, { silent: true })
      .then((msg) => {
        if (cancelled) return;
        if (msg?.success && msg.obj) {
          setInfo(msg.obj);
          setSizeMB(Math.round((msg.obj.size || 0) / 1048576));
        } else {
          setLoadError(msg?.msg || t('somethingWentWrong'));
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) setLoadError(String(err));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [open, t]);

  async function save() {
    if (!info?.supported) return;
    setSaving(true);
    try {
      const msg = await HttpUtil.post('/panel/api/server/swapSize', { sizeMB: sizeMB ?? 0 });
      if (msg?.success) {
        onSaved();
        onClose();
      }
    } finally {
      setSaving(false);
    }
  }

  return (
    <Modal
      open={open}
      title={t('pages.index.swapTitle')}
      onCancel={onClose}
      onOk={save}
      okText={t('save')}
      cancelText={t('cancel')}
      confirmLoading={saving}
      okButtonProps={{ disabled: !info?.supported || loading }}
      destroyOnHidden
    >
      <Spin spinning={loading}>
        {loadError ? (
          <Alert type="error" showIcon message={loadError} />
        ) : info && !info.supported ? (
          <Alert type="warning" showIcon message={t('pages.index.swapUnsupported')} />
        ) : info ? (
          <Space direction="vertical" size="middle" style={{ width: '100%' }}>
            <Space size="large">
              <Statistic title={t('pages.index.swap')} value={SizeFormatter.sizeFormat(info.total)} />
              <Statistic title={t('pages.index.swapUsed')} value={SizeFormatter.sizeFormat(info.used)} />
            </Space>
            <div>
              <Typography.Text strong>{t('pages.index.swapSize')}</Typography.Text>
              <InputNumber
                min={0}
                max={262144}
                step={128}
                value={sizeMB}
                onChange={(value) => setSizeMB(value ?? 0)}
                style={{ width: '100%', marginTop: 8 }}
                addonAfter="MB"
              />
            </div>
            <Typography.Text type="secondary">{t('pages.index.swapSizeHint')}</Typography.Text>
          </Space>
        ) : null}
      </Spin>
    </Modal>
  );
}
